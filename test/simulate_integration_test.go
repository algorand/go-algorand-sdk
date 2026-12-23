package test

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/cucumber/godog"

	"github.com/algorand/go-algorand-sdk/v2/client/v2/common/models"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

// @simulate.lift_log_limits, @simulate.extra_opcode_budget,
// @simulate.exec_trace_with_stack_scratch,
// @simulate.exec_trace_with_state_change_and_hash

// simulateRequest is the request built up by the "on that simulate request"
// steps and sent by "I simulate the transaction group with the simulate request".
var simulateRequest models.SimulateRequest

// methodCallBoxes are the box references the next method call carries.
var methodCallBoxes []types.AppBoxReference

func SimulateIntegrationContext(s *godog.ScenarioContext) {
	s.Step(`^I make a new simulate request\.$`, iMakeANewSimulateRequest)
	s.Step(`^I allow more logs on that simulate request\.$`, iAllowMoreLogsOnThatSimulateRequest)
	s.Step(`^I allow (\d+) more budget on that simulate request\.$`, iAllowMoreBudgetOnThatSimulateRequest)
	s.Step(`^I allow exec trace options "([^"]*)" on that simulate request\.$`, iAllowExecTraceOptionsOnThatSimulateRequest)
	s.Step(`^I simulate the transaction group with the simulate request\.$`, iSimulateTheTransactionGroupWithTheSimulateRequest)
	s.Step(`^I check the simulation result has power packs allow-more-logging\.$`, theSimulationResultHasPowerPacksAllowMoreLogging)
	s.Step(`^I check the simulation result has power packs extra-opcode-budget with extra budget (\d+)\.$`, theSimulationResultHasPowerPacksExtraOpcodeBudget)
	s.Step(`^I add a method call with the ([^"]*) account, the current application, suggested params, on complete "([^"]*)", current transaction signer, current method arguments, boxes "([^"]*)"\.$`, addMethodCallWithBoxes)
	s.Step(`^(\d+)th unit in the "([^"]*)" trace at txn-groups path "([^"]*)" should add value "([^"]*)" to stack, pop (\d+) values from stack, write value "([^"]*)" to scratch slot "([^"]*)"\.$`, traceUnitShouldChangeStackAndScratch)
	s.Step(`^(\d+)th unit in the "([^"]*)" trace at txn-groups path "([^"]*)" should write to "([^"]*)" state "([^"]*)" with new value "([^"]*)"\.$`, traceUnitShouldWriteState)
	s.Step(`^"([^"]*)" hash at txn-groups path "([^"]*)" should be "([^"]*)"\.$`, programHashAtPathShouldBe)
	s.Step(`^the current application initial "([^"]*)" state should be empty\.$`, theCurrentApplicationInitialStateShouldBeEmpty)
	s.Step(`^the current application initial "([^"]*)" state should contain "([^"]*)" with value "([^"]*)"\.$`, theCurrentApplicationInitialStateShouldContain)
}

func iMakeANewSimulateRequest() error {
	simulateRequest = models.SimulateRequest{}
	return nil
}

func iAllowMoreLogsOnThatSimulateRequest() error {
	simulateRequest.AllowMoreLogging = true
	return nil
}

func iAllowMoreBudgetOnThatSimulateRequest(budget int) error {
	simulateRequest.ExtraOpcodeBudget = uint64(budget)
	return nil
}

func iAllowExecTraceOptionsOnThatSimulateRequest(options string) error {
	config := models.SimulateTraceConfig{Enable: true}
	for _, option := range strings.Split(options, ",") {
		switch strings.TrimSpace(option) {
		case "":
		case "stack":
			config.StackChange = true
		case "scratch":
			config.ScratchChange = true
		case "state":
			config.StateChange = true
		default:
			return fmt.Errorf("unknown exec trace option %q", option)
		}
	}
	simulateRequest.ExecTraceConfig = config
	return nil
}

func iSimulateTheTransactionGroupWithTheSimulateRequest() error {
	result, err := txComposer.Simulate(context.Background(), algodV2client, simulateRequest)
	if err != nil {
		return err
	}
	simulateResponse = result.SimulateResponse
	txComposerMethodResults = result.MethodResults
	return nil
}

func theSimulationResultHasPowerPacksAllowMoreLogging() error {
	overrides := simulateResponse.EvalOverrides
	if overrides.MaxLogCalls == 0 || overrides.MaxLogSize == 0 {
		return fmt.Errorf("expected lifted log limits, got max-log-calls %d and max-log-size %d",
			overrides.MaxLogCalls, overrides.MaxLogSize)
	}
	return nil
}

func theSimulationResultHasPowerPacksExtraOpcodeBudget(budget int) error {
	if got := simulateResponse.EvalOverrides.ExtraOpcodeBudget; got != uint64(budget) {
		return fmt.Errorf("expected extra opcode budget %d, got %d", budget, got)
	}
	return nil
}

func addMethodCallWithBoxes(accountType, strOnComplete, boxes string) error {
	parsed, err := parseBoxes(boxes)
	if err != nil {
		return err
	}
	methodCallBoxes = parsed
	return addMethodCall(accountType, strOnComplete)
}

// execTraceAtPath finds the exec trace of the transaction at a txn-groups
// path: "<group>,<txn>", optionally followed by inner transaction indexes. A
// bare "<group>" means its first transaction.
func execTraceAtPath(path string) (models.SimulationTransactionExecTrace, error) {
	var indexes []int
	for _, part := range strings.Split(path, ",") {
		i, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return models.SimulationTransactionExecTrace{}, fmt.Errorf("invalid txn-groups path %q: %w", path, err)
		}
		indexes = append(indexes, i)
	}
	if len(indexes) == 1 {
		indexes = append(indexes, 0)
	}
	if indexes[0] >= len(simulateResponse.TxnGroups) {
		return models.SimulationTransactionExecTrace{}, fmt.Errorf("no txn group %d", indexes[0])
	}
	results := simulateResponse.TxnGroups[indexes[0]].TxnResults
	if indexes[1] >= len(results) {
		return models.SimulationTransactionExecTrace{}, fmt.Errorf("no transaction %d in txn group %d", indexes[1], indexes[0])
	}
	trace := results[indexes[1]].ExecTrace
	for _, inner := range indexes[2:] {
		if inner >= len(trace.InnerTrace) {
			return models.SimulationTransactionExecTrace{}, fmt.Errorf("no inner transaction %d at path %q", inner, path)
		}
		trace = trace.InnerTrace[inner]
	}
	return trace, nil
}

func traceUnitAt(index int, program, path string) (models.SimulationOpcodeTraceUnit, error) {
	trace, err := execTraceAtPath(path)
	if err != nil {
		return models.SimulationOpcodeTraceUnit{}, err
	}
	var units []models.SimulationOpcodeTraceUnit
	switch program {
	case "approval":
		units = trace.ApprovalProgramTrace
	case "clear":
		units = trace.ClearStateProgramTrace
	case "logic":
		units = trace.LogicSigTrace
	default:
		return models.SimulationOpcodeTraceUnit{}, fmt.Errorf("unknown program trace %q", program)
	}
	if index >= len(units) {
		return models.SimulationOpcodeTraceUnit{}, fmt.Errorf("%s trace at path %q has %d units, no unit %d", program, path, len(units), index)
	}
	return units[index], nil
}

// parseAvmValue parses "uint64:<n>" or "bytes:<base64>".
func parseAvmValue(s string) (models.AvmValue, error) {
	kind, value, ok := strings.Cut(s, ":")
	if !ok {
		return models.AvmValue{}, fmt.Errorf("invalid AVM value %q", s)
	}
	switch kind {
	case "uint64":
		n, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return models.AvmValue{}, fmt.Errorf("invalid AVM value %q: %w", s, err)
		}
		return models.AvmValue{Type: 2, Uint: n}, nil
	case "bytes":
		b, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			return models.AvmValue{}, fmt.Errorf("invalid AVM value %q: %w", s, err)
		}
		return models.AvmValue{Type: 1, Bytes: b}, nil
	default:
		return models.AvmValue{}, fmt.Errorf("invalid AVM value type in %q", s)
	}
}

func avmValueEqual(a, b models.AvmValue) bool {
	return a.Type == b.Type && a.Uint == b.Uint && bytes.Equal(a.Bytes, b.Bytes)
}

func traceUnitShouldChangeStackAndScratch(index int, program, path, stackAdditions string, popCount int, scratchValue, scratchSlot string) error {
	unit, err := traceUnitAt(index, program, path)
	if err != nil {
		return err
	}

	var expectedAdditions []models.AvmValue
	if stackAdditions != "" {
		for _, s := range strings.Split(stackAdditions, ",") {
			v, err := parseAvmValue(s)
			if err != nil {
				return err
			}
			expectedAdditions = append(expectedAdditions, v)
		}
	}
	if len(unit.StackAdditions) != len(expectedAdditions) {
		return fmt.Errorf("unit %d: expected %d stack additions, got %d", index, len(expectedAdditions), len(unit.StackAdditions))
	}
	for i := range expectedAdditions {
		if !avmValueEqual(unit.StackAdditions[i], expectedAdditions[i]) {
			return fmt.Errorf("unit %d: stack addition %d is %+v, expected %+v", index, i, unit.StackAdditions[i], expectedAdditions[i])
		}
	}

	if unit.StackPopCount != uint64(popCount) {
		return fmt.Errorf("unit %d: expected %d stack pops, got %d", index, popCount, unit.StackPopCount)
	}

	if scratchSlot == "" {
		if len(unit.ScratchChanges) != 0 {
			return fmt.Errorf("unit %d: expected no scratch changes, got %+v", index, unit.ScratchChanges)
		}
		return nil
	}
	slot, err := strconv.ParseUint(scratchSlot, 10, 64)
	if err != nil {
		return err
	}
	expected, err := parseAvmValue(scratchValue)
	if err != nil {
		return err
	}
	if len(unit.ScratchChanges) != 1 {
		return fmt.Errorf("unit %d: expected 1 scratch change, got %+v", index, unit.ScratchChanges)
	}
	change := unit.ScratchChanges[0]
	if change.Slot != slot || !avmValueEqual(change.NewValue, expected) {
		return fmt.Errorf("unit %d: expected slot %d to become %+v, got slot %d = %+v", index, slot, expected, change.Slot, change.NewValue)
	}
	return nil
}

func traceUnitShouldWriteState(index int, program, path, stateType, key, newValue string) error {
	unit, err := traceUnitAt(index, program, path)
	if err != nil {
		return err
	}
	expected, err := parseAvmValue(newValue)
	if err != nil {
		return err
	}
	appStateType, err := appStateTypeCode(stateType)
	if err != nil {
		return err
	}
	if len(unit.StateChanges) != 1 {
		return fmt.Errorf("unit %d: expected 1 state change, got %+v", index, unit.StateChanges)
	}
	change := unit.StateChanges[0]
	if change.AppStateType != appStateType {
		return fmt.Errorf("unit %d: expected a %s state change, got app-state-type %q", index, stateType, change.AppStateType)
	}
	if change.Operation != "w" {
		return fmt.Errorf("unit %d: expected a write, got operation %q", index, change.Operation)
	}
	if string(change.Key) != key {
		return fmt.Errorf("unit %d: expected key %q, got %q", index, key, change.Key)
	}
	if !avmValueEqual(change.NewValue, expected) {
		return fmt.Errorf("unit %d: expected new value %+v, got %+v", index, expected, change.NewValue)
	}
	if stateType == "local" && change.Account != transientAccount.Address.String() {
		return fmt.Errorf("unit %d: expected a local state write for %s, got %s", index, transientAccount.Address, change.Account)
	}
	return nil
}

// appStateTypeCode maps a state name to algod's app-state-type code.
func appStateTypeCode(stateType string) (string, error) {
	switch stateType {
	case "global":
		return "g", nil
	case "local":
		return "l", nil
	case "box":
		return "b", nil
	default:
		return "", fmt.Errorf("unknown state type %q", stateType)
	}
}

func programHashAtPathShouldBe(program, path, b64Hash string) error {
	trace, err := execTraceAtPath(path)
	if err != nil {
		return err
	}
	var hash []byte
	switch program {
	case "approval":
		hash = trace.ApprovalProgramHash
	case "clear":
		hash = trace.ClearStateProgramHash
	case "logic":
		hash = trace.LogicSigHash
	default:
		return fmt.Errorf("unknown program %q", program)
	}
	if got := base64.StdEncoding.EncodeToString(hash); got != b64Hash {
		return fmt.Errorf("expected %s hash %s, got %s", program, b64Hash, got)
	}
	return nil
}

// currentAppInitialKvs returns the initial key-values of one kind of state of
// the current application, and whether the simulation reported that state.
func currentAppInitialKvs(stateType string) ([]models.AvmKeyValue, bool, error) {
	for _, app := range simulateResponse.InitialStates.AppInitialStates {
		if app.Id != applicationId {
			continue
		}
		switch stateType {
		case "global":
			return app.AppGlobals.Kvs, len(app.AppGlobals.Kvs) > 0, nil
		case "box":
			return app.AppBoxes.Kvs, len(app.AppBoxes.Kvs) > 0, nil
		case "local":
			for _, local := range app.AppLocals {
				if local.Account == transientAccount.Address.String() {
					return local.Kvs, true, nil
				}
			}
			return nil, false, nil
		default:
			return nil, false, fmt.Errorf("unknown state type %q", stateType)
		}
	}
	return nil, false, nil
}

func theCurrentApplicationInitialStateShouldBeEmpty(stateType string) error {
	kvs, _, err := currentAppInitialKvs(stateType)
	if err != nil {
		return err
	}
	if len(kvs) != 0 {
		return fmt.Errorf("expected empty initial %s state, got %+v", stateType, kvs)
	}
	return nil
}

func theCurrentApplicationInitialStateShouldContain(stateType, key, value string) error {
	expected, err := parseAvmValue(value)
	if err != nil {
		return err
	}
	kvs, found, err := currentAppInitialKvs(stateType)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("no initial %s state reported for app %d", stateType, applicationId)
	}
	for _, kv := range kvs {
		if string(kv.Key) == key {
			if !avmValueEqual(kv.Value, expected) {
				return fmt.Errorf("initial %s state %q is %+v, expected %+v", stateType, key, kv.Value, expected)
			}
			return nil
		}
	}
	return fmt.Errorf("initial %s state has no key %q: %+v", stateType, key, kvs)
}
