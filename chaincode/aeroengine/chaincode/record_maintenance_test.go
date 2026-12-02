package chaincode

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Reuse the existing request -> transfer -> start-maintenance fixture.
func newRecordMaintenanceTestStub(t *testing.T) *maintenanceWriteTrackingStub {
	t.Helper()

	stub := &maintenanceWriteTrackingStub{
		testLedgerStub: newTestLedgerStub(),
	}
	seedStatusInProgress(t, stub)

	changeStatusTestEngine(t, stub, func(engine *Engine) {
		engine.OperationalStatus = OperationalStatusUnserviceable
		engine.TotalFlightMinutes = 12000
		engine.TotalFlightCycles = 4500
		engine.LastMaintenanceRecordID = "REC-PREVIOUS"
		engine.Location = "Casablanca"
		engine.StatusReason = "Maintenance in progress"
		engine.StatusEvidenceHash = strings.Repeat("b", 64)
		engine.CreatedAt = "2024-05-15T09:00:00Z"
		engine.CreatedBy = "original-airline-client"
	})

	// A previous record and index must survive the new completion.
	previous := MaintenanceRecord{
		DocType:     maintenanceRecordObjectType,
		RecordID:    "REC-PREVIOUS",
		RequestID:   "REQ-PREVIOUS",
		EngineID:    "ENGINE-001",
		ProviderMSP: Org2MSP,
		Outcome:     MaintenanceOutcomeServiceable,
		RecordedAt:  "2026-10-01T10:00:00Z",
	}
	key, err := maintenanceRecordKey(stub, previous.RecordID)
	if err != nil {
		t.Fatal(err)
	}
	if err := putJSONState(stub, key, &previous); err != nil {
		t.Fatal(err)
	}
	indexKey, err := maintenanceRecordByEngineKey(
		stub, previous.EngineID, previous.RecordID,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := putJSONState(stub, indexKey, previous.RecordID); err != nil {
		t.Fatal(err)
	}

	stub.writes = 0
	return stub
}

func recordMaintenanceTestTime() time.Time {
	return statusTestTime().Add(10 * time.Minute)
}

func validRecordMaintenanceTestInput() RecordMaintenanceInput {
	return RecordMaintenanceInput{
		RecordID:            "REC-001",
		RequestID:           "REQ-001",
		EngineID:            "ENGINE-001",
		TechnicianReference: "TECH-042",
		WorkOrderReference:  "WO-001",
		MaintenanceType:     "SCHEDULED_INSPECTION",
		Findings:            "Oil filter contamination observed",
		ActionsPerformed:    "Filter replaced and system inspected",
		PartsReplaced: []PartReplacement{
			{
				PartNumber:            "FILTER-001",
				RemovedSerialNumber:   "OLD-001",
				InstalledSerialNumber: "NEW-001",
			},
		},
		FlightMinutesAtMaintenance: 12300,
		FlightCyclesAtMaintenance:  4560,
		Outcome:                    MaintenanceOutcomeServiceable,
		WorkCompletedAt: recordMaintenanceTestTime().
			Add(-time.Minute).Format(time.RFC3339Nano),
		EvidenceHashes:       []string{strings.Repeat("a", 64)},
		RegulatoryReferences: []string{"AMM 79-00-00"},
	}
}

func recordMaintenanceTestJSON(t *testing.T, value interface{}) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func recordMaintenanceTestPayload(t *testing.T) map[string]interface{} {
	t.Helper()
	var payload map[string]interface{}
	err := json.Unmarshal(
		[]byte(recordMaintenanceTestJSON(t, validRecordMaintenanceTestInput())),
		&payload,
	)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func recordMaintenanceTestState(stub *maintenanceWriteTrackingStub) map[string][]byte {
	state := make(map[string][]byte, len(stub.state))
	for key, value := range stub.state {
		state[key] = append([]byte(nil), value...)
	}
	return state
}

func assertRecordMaintenanceRejected(
	t *testing.T,
	stub *maintenanceWriteTrackingStub,
	inputJSON, prefix string,
) {
	t.Helper()
	before := recordMaintenanceTestState(stub)
	stub.writes = 0

	result, err := recordMaintenance(
		stub,
		recordMaintenanceTestTime(),
		strings.Repeat("c", 64),
		"maintenance-client",
		inputJSON,
	)
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("expected %s error, got %v", prefix, err)
	}
	if result != nil {
		t.Fatal("rejected completion returned a record")
	}
	if stub.writes != 0 || !reflect.DeepEqual(stub.state, before) {
		t.Fatal("rejected completion modified ledger state")
	}
}

func TestRecordMaintenanceCompletesWorkflow(t *testing.T) {
	for _, outcome := range []string{
		MaintenanceOutcomeServiceable,
		MaintenanceOutcomeUnserviceable,
	} {
		t.Run(outcome, func(t *testing.T) {
			stub := newRecordMaintenanceTestStub(t)
			beforeState := recordMaintenanceTestState(stub)
			beforeEngine, err := readEngine(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}
			requestKey, err := maintenanceRequestKey(stub, "REQ-001")
			if err != nil {
				t.Fatal(err)
			}
			var beforeRequest MaintenanceRequest
			found, err := getJSONState(stub, requestKey, &beforeRequest)
			if err != nil || !found {
				t.Fatalf("failed to read active request: found=%v err=%v", found, err)
			}

			input := validRecordMaintenanceTestInput()
			input.Outcome = outcome
			txTime := recordMaintenanceTestTime()
			txID := strings.Repeat("c", 64)
			timestamp := txTime.UTC().Format(time.RFC3339Nano)

			expectedRecord := &MaintenanceRecord{
				DocType:                    maintenanceRecordObjectType,
				RecordID:                   input.RecordID,
				RequestID:                  input.RequestID,
				EngineID:                   input.EngineID,
				ProviderMSP:                Org2MSP,
				TechnicianReference:        input.TechnicianReference,
				WorkOrderReference:         input.WorkOrderReference,
				MaintenanceType:            input.MaintenanceType,
				Findings:                   input.Findings,
				ActionsPerformed:           input.ActionsPerformed,
				PartsReplaced:              input.PartsReplaced,
				FlightMinutesAtMaintenance: input.FlightMinutesAtMaintenance,
				FlightCyclesAtMaintenance:  input.FlightCyclesAtMaintenance,
				Outcome:                    outcome,
				WorkCompletedAt:            input.WorkCompletedAt,
				EvidenceHashes:             input.EvidenceHashes,
				RegulatoryReferences:       input.RegulatoryReferences,
				RecordedAt:                 timestamp,
				RecordedBy:                 "maintenance-client",
				TransactionID:              txID,
			}

			// Expected values above stay normalized; only submitted values change.
			input.RecordID = " rec-001 "
			input.RequestID = " req-001 "
			input.EngineID = " engine-001 "
			input.TechnicianReference = " TECH-042 "
			input.EvidenceHashes = []string{strings.Repeat("A", 64)}

			record, err := recordMaintenance(
				stub, txTime, txID, "maintenance-client",
				recordMaintenanceTestJSON(t, input),
			)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(record, expectedRecord) {
				t.Fatalf("unexpected returned record:\ngot  %+v\nwant %+v", record, expectedRecord)
			}

			recordKey, err := maintenanceRecordKey(stub, "REC-001")
			if err != nil {
				t.Fatal(err)
			}
			var storedRecord MaintenanceRecord
			found, err = getJSONState(stub, recordKey, &storedRecord)
			if err != nil || !found || !reflect.DeepEqual(&storedRecord, expectedRecord) {
				t.Fatalf("incorrect persisted record: found=%v err=%v value=%+v", found, err, storedRecord)
			}

			indexKey, err := maintenanceRecordByEngineKey(stub, "ENGINE-001", "REC-001")
			if err != nil {
				t.Fatal(err)
			}
			var indexedID string
			found, err = getJSONState(stub, indexKey, &indexedID)
			if err != nil || !found || indexedID != "REC-001" {
				t.Fatalf("incorrect record index: found=%v id=%q err=%v", found, indexedID, err)
			}

			expectedRequest := beforeRequest
			expectedRequest.Status = RequestStatusCompleted
			expectedRequest.UpdatedAt = timestamp
			expectedRequest.CompletedAt = timestamp
			var storedRequest MaintenanceRequest
			found, err = getJSONState(stub, requestKey, &storedRequest)
			if err != nil || !found || !reflect.DeepEqual(storedRequest, expectedRequest) {
				t.Fatalf("incorrect completed request: found=%v err=%v value=%+v", found, err, storedRequest)
			}

			expectedEngine := *beforeEngine
			expectedEngine.MaintenanceStatus = MaintenanceStatusCompleted
			expectedEngine.OperationalStatus = outcome
			expectedEngine.TotalFlightMinutes = expectedRecord.FlightMinutesAtMaintenance
			expectedEngine.TotalFlightCycles = expectedRecord.FlightCyclesAtMaintenance
			expectedEngine.ActiveMaintenanceRequestID = ""
			expectedEngine.LastMaintenanceRecordID = "REC-001"
			expectedEngine.UpdatedAt = timestamp
			expectedEngine.UpdatedBy = "maintenance-client"

			engine, err := readEngine(stub, "ENGINE-001")
			if err != nil || !reflect.DeepEqual(engine, &expectedEngine) {
				t.Fatalf("incorrect engine after completion: err=%v value=%+v", err, engine)
			}
			if engine.CustodianMSP != Org2MSP {
				t.Fatal("completion must leave custody with Org2 until a transfer")
			}

			engineKeyValue, err := engineKey(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range beforeState {
				if key == engineKeyValue || key == requestKey {
					continue
				}
				if !reflect.DeepEqual(stub.state[key], value) {
					t.Fatalf("completion changed unrelated or historical record %q", key)
				}
			}

			// Completed work permits return even when the outcome is UNSERVICEABLE.
			returnTime := txTime.Add(time.Minute)
			transfer, err := transferEngine(
				stub, returnTime, strings.Repeat("d", 64),
				Org2MSP, "maintenance-client", "ENGINE-001",
				Org1MSP, record.RecordID,
			)
			if err != nil {
				t.Fatalf("return transfer failed: %v", err)
			}
			if transfer.ReferenceID != record.RecordID ||
				transfer.FromMSP != Org2MSP || transfer.ToMSP != Org1MSP {
				t.Fatalf("incorrect return transfer: %+v", transfer)
			}
			expectedEngine.CustodianMSP = Org1MSP
			expectedEngine.UpdatedAt = returnTime.UTC().Format(time.RFC3339Nano)
			engine, err = readEngine(stub, "ENGINE-001")
			if err != nil || !reflect.DeepEqual(engine, &expectedEngine) {
				t.Fatalf("incorrect engine after return transfer: err=%v value=%+v", err, engine)
			}
		})
	}
}

func TestRecordMaintenanceAcceptsMetricAndTimeBoundaries(t *testing.T) {
	for _, totals := range []struct {
		name    string
		minutes int64
		cycles  int64
	}{
		{"explicit zeros", 0, 0},
		{"unchanged positive totals", 12000, 4500},
	} {
		t.Run(totals.name, func(t *testing.T) {
			stub := newRecordMaintenanceTestStub(t)
			changeStatusTestEngine(t, stub, func(engine *Engine) {
				engine.TotalFlightMinutes = totals.minutes
				engine.TotalFlightCycles = totals.cycles
			})
			payload := recordMaintenanceTestPayload(t)
			payload["flightMinutesAtMaintenance"] = totals.minutes
			payload["flightCyclesAtMaintenance"] = totals.cycles
			// Equal instants are allowed, even with a different time-zone offset.
			payload["workCompletedAt"] = recordMaintenanceTestTime().
				In(time.FixedZone("UTC+1", 3600)).Format(time.RFC3339Nano)
			for _, name := range []string{
				"partsReplaced", "evidenceHashes", "regulatoryReferences",
			} {
				delete(payload, name)
			}

			record, err := recordMaintenance(
				stub, recordMaintenanceTestTime(), strings.Repeat("c", 64),
				"maintenance-client", recordMaintenanceTestJSON(t, payload),
			)
			if err != nil {
				t.Fatal(err)
			}
			if record.FlightMinutesAtMaintenance != totals.minutes ||
				record.FlightCyclesAtMaintenance != totals.cycles {
				t.Fatal("explicit numeric values were not preserved")
			}
			key, err := maintenanceRecordKey(stub, record.RecordID)
			if err != nil {
				t.Fatal(err)
			}
			var stored MaintenanceRecord
			found, err := getJSONState(stub, key, &stored)
			if err != nil || !found {
				t.Fatalf("failed to retrieve record: found=%v err=%v", found, err)
			}
			for _, value := range []*MaintenanceRecord{record, &stored} {
				if value.PartsReplaced == nil || len(value.PartsReplaced) != 0 ||
					value.EvidenceHashes == nil || len(value.EvidenceHashes) != 0 ||
					value.RegulatoryReferences == nil || len(value.RegulatoryReferences) != 0 {
					t.Fatal("omitted optional arrays must be persisted and returned as []")
				}
			}
		})
	}
}

func TestRecordMaintenanceRejectsInvalidJSON(t *testing.T) {
	valid := recordMaintenanceTestJSON(t, validRecordMaintenanceTestInput())
	for _, test := range []struct{ name, input string }{
		{"malformed JSON", "{"},
		{"trailing object", valid + "{}"},
		{"trailing garbage", valid + "oops"},
		{"null input", "null"},
		{"array input", "[]"},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertRecordMaintenanceRejected(
				t, newRecordMaintenanceTestStub(t), test.input, "VALIDATION_ERROR:",
			)
		})
	}
}

func TestRecordMaintenanceRequiresExplicitMetrics(t *testing.T) {
	for _, field := range []string{
		"flightMinutesAtMaintenance", "flightCyclesAtMaintenance",
	} {
		for _, mode := range []string{"omitted", "null"} {
			t.Run(field+"/"+mode, func(t *testing.T) {
				payload := recordMaintenanceTestPayload(t)
				if mode == "omitted" {
					delete(payload, field)
				} else {
					payload[field] = nil
				}
				// Zero current totals ensure rejection is about required input,
				// rather than an accidental decrease from positive totals.
				stub := newRecordMaintenanceTestStub(t)
				changeStatusTestEngine(t, stub, func(engine *Engine) {
					engine.TotalFlightMinutes = 0
					engine.TotalFlightCycles = 0
				})
				assertRecordMaintenanceRejected(
					t, stub, recordMaintenanceTestJSON(t, payload), "VALIDATION_ERROR:",
				)
			})
		}
	}
}

func TestRecordMaintenanceRejectsInvalidFields(t *testing.T) {
	for _, field := range []string{
		"recordId", "requestId", "engineId", "technicianReference",
		"workOrderReference", "maintenanceType", "findings",
		"actionsPerformed", "outcome", "workCompletedAt",
	} {
		t.Run("missing/"+field, func(t *testing.T) {
			payload := recordMaintenanceTestPayload(t)
			delete(payload, field)
			assertRecordMaintenanceRejected(
				t, newRecordMaintenanceTestStub(t),
				recordMaintenanceTestJSON(t, payload), "VALIDATION_ERROR:",
			)
		})
	}

	tests := []struct {
		name  string
		field string
		value interface{}
	}{
		{"invalid ID", "recordId", "bad id"},
		{"blank findings", "findings", "   "},
		{"overlong actions", "actionsPerformed", strings.Repeat("a", 1001)},
		{"negative minutes", "flightMinutesAtMaintenance", -1},
		{"negative cycles", "flightCyclesAtMaintenance", -1},
		{"fractional minutes", "flightMinutesAtMaintenance", 12.5},
		{"string cycles", "flightCyclesAtMaintenance", "4500"},
		{"invalid outcome", "outcome", OperationalStatusRetired},
		{"lowercase outcome", "outcome", "serviceable"},
		{"invalid timestamp", "workCompletedAt", "01/12/2026"},
		{
			"future by one nanosecond", "workCompletedAt",
			recordMaintenanceTestTime().Add(time.Nanosecond).Format(time.RFC3339Nano),
		},
		{"invalid hash", "evidenceHashes", []string{strings.Repeat("z", 64)}},
		{"empty hash", "evidenceHashes", []string{""}},
		{"blank part number", "partsReplaced", []PartReplacement{{PartNumber: " "}}},
		{"blank regulatory reference", "regulatoryReferences", []string{" "}},
		{"caller supplied provider", "providerMsp", Org1MSP},
		{"caller supplied recorder", "recordedBy", "someone-else"},
		{"caller supplied recorded time", "recordedAt", "2026-11-27T10:00:00Z"},
		{"caller supplied transaction ID", "transactionId", "FAKE-TX"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := recordMaintenanceTestPayload(t)
			payload[test.field] = test.value
			assertRecordMaintenanceRejected(
				t, newRecordMaintenanceTestStub(t),
				recordMaintenanceTestJSON(t, payload), "VALIDATION_ERROR:",
			)
		})
	}
}

func TestRecordMaintenanceRejectsInvalidWorkflow(t *testing.T) {
	tests := []struct {
		name    string
		engine  func(*Engine)
		request func(*MaintenanceRequest)
		input   func(*RecordMaintenanceInput)
	}{
		{
			name:   "Org1 holds custody",
			engine: func(e *Engine) { e.CustodianMSP = Org1MSP },
		},
		{
			name:   "retired engine",
			engine: func(e *Engine) { e.OperationalStatus = OperationalStatusRetired },
		},
		{
			name:   "work has not started",
			engine: func(e *Engine) { e.MaintenanceStatus = MaintenanceStatusAwaitingMaintenanceStart },
		},
		{
			name:   "work paused for parts",
			engine: func(e *Engine) { e.MaintenanceStatus = MaintenanceStatusAwaitingParts },
		},
		{
			name:   "no active request",
			engine: func(e *Engine) { e.ActiveMaintenanceRequestID = "" },
		},
		{
			name:  "wrong request reference",
			input: func(i *RecordMaintenanceInput) { i.RequestID = "REQ-OTHER" },
		},
		{
			name:    "request belongs to another engine",
			request: func(r *MaintenanceRequest) { r.EngineID = "ENGINE-002" },
		},
		{
			name:    "wrong provider",
			request: func(r *MaintenanceRequest) { r.AssignedToMSP = Org1MSP },
		},
		{
			name:    "request not in progress",
			request: func(r *MaintenanceRequest) { r.Status = RequestStatusRequested },
		},
		{
			name:    "request already completed",
			request: func(r *MaintenanceRequest) { r.Status = RequestStatusCompleted },
		},
		{
			name:    "request already has completedAt",
			request: func(r *MaintenanceRequest) { r.CompletedAt = "2026-11-27T10:15:00Z" },
		},
		{
			name:  "minutes decrease",
			input: func(i *RecordMaintenanceInput) { i.FlightMinutesAtMaintenance = 11999 },
		},
		{
			name:  "cycles decrease",
			input: func(i *RecordMaintenanceInput) { i.FlightCyclesAtMaintenance = 4499 },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := newRecordMaintenanceTestStub(t)
			input := validRecordMaintenanceTestInput()
			if test.engine != nil {
				changeStatusTestEngine(t, stub, test.engine)
			}
			if test.request != nil {
				changeStatusTestRequest(t, stub, test.request)
			}
			if test.input != nil {
				test.input(&input)
			}
			assertRecordMaintenanceRejected(
				t, stub, recordMaintenanceTestJSON(t, input), "CONFLICT:",
			)
		})
	}
}

func TestRecordMaintenanceRejectsMissingRecords(t *testing.T) {
	for _, name := range []string{"engine", "active request"} {
		t.Run(name, func(t *testing.T) {
			stub := newRecordMaintenanceTestStub(t)
			var key string
			var err error
			if name == "engine" {
				key, err = engineKey(stub, "ENGINE-001")
			} else {
				key, err = maintenanceRequestKey(stub, "REQ-001")
			}
			if err != nil {
				t.Fatal(err)
			}
			delete(stub.state, key)
			assertRecordMaintenanceRejected(
				t, stub,
				recordMaintenanceTestJSON(t, validRecordMaintenanceTestInput()),
				"NOT_FOUND:",
			)
		})
	}
}

func TestRecordMaintenanceRejectsDuplicateRecordID(t *testing.T) {
	stub := newRecordMaintenanceTestStub(t)
	// Keep the target workflow valid so this isolates global ID uniqueness.
	existing := MaintenanceRecord{
		DocType:     maintenanceRecordObjectType,
		RecordID:    "REC-001",
		RequestID:   "REQ-OTHER",
		EngineID:    "ENGINE-OTHER",
		ProviderMSP: Org2MSP,
		Outcome:     MaintenanceOutcomeUnserviceable,
	}
	key, err := maintenanceRecordKey(stub, existing.RecordID)
	if err != nil {
		t.Fatal(err)
	}
	if err := putJSONState(stub, key, &existing); err != nil {
		t.Fatal(err)
	}
	assertRecordMaintenanceRejected(
		t, stub,
		recordMaintenanceTestJSON(t, validRecordMaintenanceTestInput()),
		"CONFLICT:",
	)
}
