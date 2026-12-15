//go:build !falcon

package test

import (
	"fmt"

	"github.com/algorand/go-algorand-sdk/v2/crypto"
)

func genFalconKey() error {
	return fmt.Errorf("sdk built without falcon support")
}

func loadFalconKey() error {
	return fmt.Errorf("sdk built without falcon support")
}

func mnForFalcon(_ string) error {
	return fmt.Errorf("sdk built without falcon support")
}

func dataFactoryPQSigner(_, _ []byte) (crypto.PQSigner, error) {
	return nil, fmt.Errorf("sdk built without falcon support")
}
