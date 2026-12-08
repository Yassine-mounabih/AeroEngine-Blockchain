package main

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Yassine-mounabih/AeroEngine-Blockchain/chaincode/aeroengine/chaincode"
	"github.com/hyperledger/fabric-contract-api-go/v2/metadata"
)

func TestNewChaincode(t *testing.T) {
	cc, err := newChaincode()
	if err != nil {
		t.Fatalf("cannot construct chaincode: %v", err)
	}
	if cc == nil || cc.TransactionSerializer == nil {
		t.Fatal("chaincode and transaction serializer must be initialized")
	}
}

func TestEngineHistoryFabricSerialization(t *testing.T) {
	cc, err := newChaincode()
	if err != nil {
		t.Fatal(err)
	}
	resultType := reflect.TypeOf([]*chaincode.EngineHistoryEntry{})
	components := metadata.ComponentMetadata{}
	schema, err := metadata.GetSchema(resultType, &components)
	if err != nil {
		t.Fatalf("cannot generate history response schema: %v", err)
	}
	contractMetadata := metadata.ContractChaincodeMetadata{
		Components: components,
		Contracts: map[string]metadata.ContractMetadata{
			"SmartContract": {
				Transactions: []metadata.TransactionMetadata{{
					Name:    "GetEngineHistory",
					Returns: metadata.ReturnMetadata{Schema: schema},
				}},
			},
		},
	}
	if err := contractMetadata.CompileSchemas(); err != nil {
		t.Fatalf("cannot compile history response schema: %v", err)
	}
	returns := contractMetadata.Contracts["SmartContract"].Transactions[0].Returns
	snapshot := `{"docType":"ENGINE","engineId":"ENGINE-001","totalFlightMinutes":9223372036854775807,"extraField":{"source":"archive"}}`
	tests := []struct {
		name      string
		history   []*chaincode.EngineHistoryEntry
		wantValue string
	}{
		{
			name: "snapshot preserves extra fields and int64 precision",
			history: []*chaincode.EngineHistoryEntry{{
				TxID: "TX-SNAPSHOT", Timestamp: "2026-12-01T12:00:00Z",
				Value: json.RawMessage(snapshot),
			}},
			wantValue: snapshot,
		},
		{
			name: "deletion preserves JSON null",
			history: []*chaincode.EngineHistoryEntry{{
				TxID: "TX-DELETE", Timestamp: "2026-12-01T12:01:00Z",
				IsDelete: true, Value: json.RawMessage("null"),
			}},
			wantValue: "null",
		},
		{name: "empty history is an array", history: make([]*chaincode.EngineHistoryEntry, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := cc.TransactionSerializer.ToString(
				reflect.ValueOf(tt.history), resultType, &returns, &components,
			)
			if err != nil {
				t.Fatalf("Fabric rejected the history response: %v", err)
			}
			if len(tt.history) == 0 {
				if encoded != "[]" {
					t.Fatalf("expected [], got %s", encoded)
				}
				return
			}
			var decoded []struct {
				IsDelete bool            `json:"isDelete"`
				Value    json.RawMessage `json:"value"`
			}
			if err := json.Unmarshal([]byte(encoded), &decoded); err != nil {
				t.Fatalf("invalid serialized history: %v", err)
			}
			if len(decoded) != 1 || string(decoded[0].Value) != tt.wantValue || decoded[0].IsDelete != tt.history[0].IsDelete {
				t.Fatalf("history response changed during serialization: %s", encoded)
			}
		})
	}
}
