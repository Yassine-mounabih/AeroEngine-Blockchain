package main

import (
	"log"

	"github.com/Yassine-mounabih/AeroEngine-Blockchain/chaincode/aeroengine/chaincode"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// newChaincode constructs the same contract used by the executable and tests.
func newChaincode() (*contractapi.ContractChaincode, error) {
	return contractapi.NewChaincode(&chaincode.SmartContract{})
}

func main() {
	aeroengine, err := newChaincode()
	if err != nil {
		log.Fatalf("failed to create aeroengine chaincode: %v", err)
	}

	if err := aeroengine.Start(); err != nil {
		log.Fatalf("failed to start aeroengine chaincode: %v", err)
	}
}
