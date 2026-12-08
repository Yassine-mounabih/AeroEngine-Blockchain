package chaincode

import (
	"fmt"

	"github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// ============================================================
// ORGANIZATION IDENTIFIERS
// ============================================================

const (
	Org1MSP = "Org1MSP"
	Org2MSP = "Org2MSP"
)

// ============================================================
// REQUIRE A SPECIFIC ORGANIZATION
// ============================================================

// requireMSP verifies that the transaction submitter belongs
// to the expected organization.
//
// Returns the authenticated client's identity ID.
//
// It does not identify the peer executing the transaction.
// It identifies the client that submitted the proposal.

func requireMSP(
	ctx contractapi.TransactionContextInterface,
	expectedMSP string,
) (string, error) {

	if expectedMSP == "" {
		return "", fmt.Errorf("expected MSP cannot be empty")
	}

	stub := ctx.GetStub()

	callerMSP, err := cid.GetMSPID(stub)
	if err != nil {
		return "", fmt.Errorf(
			"failed to retrieve caller MSP: %w",
			err,
		)
	}

	if callerMSP != expectedMSP {
		return "", fmt.Errorf(
			"FORBIDDEN: unauthorized organization: expected %s, got %s",
			expectedMSP,
			callerMSP,
		)
	}

	clientID, err := cid.GetID(stub)
	if err != nil {
		return "", fmt.Errorf(
			"failed to retrieve caller identity: %w",
			err,
		)
	}

	if clientID == "" {
		return "", fmt.Errorf("caller identity is empty")
	}

	return clientID, nil
}

// ============================================================
// ALLOW EITHER PROJECT ORGANIZATION
// ============================================================

// requireOrganization permits authenticated identities
// belonging to Org1MSP or Org2MSP.
//
// Returns the caller MSP and client identity ID.
//
// Intended for shared read operations.

func requireOrganization(
	ctx contractapi.TransactionContextInterface,
) (string, string, error) {

	stub := ctx.GetStub()

	callerMSP, err := cid.GetMSPID(stub)
	if err != nil {
		return "", "", fmt.Errorf(
			"failed to retrieve caller MSP: %w",
			err,
		)
	}

	if callerMSP != Org1MSP && callerMSP != Org2MSP {
		return "", "", fmt.Errorf(
			"FORBIDDEN: organization %s is not authorized",
			callerMSP,
		)
	}

	clientID, err := cid.GetID(stub)
	if err != nil {
		return "", "", fmt.Errorf(
			"failed to retrieve caller identity: %w",
			err,
		)
	}

	if clientID == "" {
		return "", "", fmt.Errorf("caller identity is empty")
	}

	return callerMSP, clientID, nil
}
