package chaincode

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func statusTestTime() time.Time {
	return transferTestTime().Add(10*time.Minute + 123*time.Nanosecond)
}

func seedStatusBase(t *testing.T, stub ledgerStub) {
	t.Helper()
	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())
}

func seedStatusAtProvider(t *testing.T, stub ledgerStub) {
	t.Helper()

	seedTransferToMaintenance(t, stub)

	_, err := transferEngine(
		stub,
		transferTestTime(),
		"TX-TRANSFER-STATUS",
		Org1MSP,
		"airline-client",
		"ENGINE-001",
		Org2MSP,
		"REQ-001",
	)
	if err != nil {
		t.Fatal(err)
	}
}

func seedStatusInProgress(t *testing.T, stub ledgerStub) {
	t.Helper()
	seedStatusAtProvider(t, stub)

	_, err := updateEngineStatus(
		stub,
		transferTestTime().Add(time.Minute),
		Org2MSP,
		"maintenance-client",
		"ENGINE-001",
		MaintenanceStatusInProgress,
		"Maintenance started",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
}

func seedStatusAwaitingParts(t *testing.T, stub ledgerStub) {
	t.Helper()
	seedStatusInProgress(t, stub)

	_, err := updateEngineStatus(
		stub,
		transferTestTime().Add(2*time.Minute),
		Org2MSP,
		"maintenance-client",
		"ENGINE-001",
		MaintenanceStatusAwaitingParts,
		"Waiting for replacement parts",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
}

func changeStatusTestEngine(
	t *testing.T,
	stub ledgerStub,
	change func(*Engine),
) {
	t.Helper()

	engine, err := readEngine(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	change(engine)
	seedMaintenanceTestEngine(t, stub, *engine)
}

func changeStatusTestRequest(
	t *testing.T,
	stub ledgerStub,
	change func(*MaintenanceRequest),
) {
	t.Helper()

	key, err := maintenanceRequestKey(stub, "REQ-001")
	if err != nil {
		t.Fatal(err)
	}

	var request MaintenanceRequest
	found, err := getJSONState(stub, key, &request)
	if err != nil || !found {
		t.Fatalf("failed to load request: %v", err)
	}

	change(&request)

	if err := putJSONState(stub, key, &request); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateEngineStatusSuccess(t *testing.T) {
	tests := []struct {
		name            string
		seed            func(*testing.T, ledgerStub)
		callerMSP       string
		newStatus       string
		wantOperational string
		wantMaintenance string
		wantWrites      int
		evidenceHash    string
	}{
		{
			name:            "Org1 marks engine unserviceable",
			seed:            seedStatusBase,
			callerMSP:       Org1MSP,
			newStatus:       "UNSERVICEABLE",
			wantOperational: "UNSERVICEABLE",
			wantMaintenance: MaintenanceStatusNone,
			wantWrites:      1,
			evidenceHash:    strings.Repeat("A", 64),
		},
		{
			name:            "Org2 marks engine unserviceable",
			seed:            seedStatusAtProvider,
			callerMSP:       Org2MSP,
			newStatus:       "UNSERVICEABLE",
			wantOperational: "UNSERVICEABLE",
			wantMaintenance: MaintenanceStatusAwaitingMaintenanceStart,
			wantWrites:      1,
		},
		{
			name:            "Org1 retires engine",
			seed:            seedStatusBase,
			callerMSP:       Org1MSP,
			newStatus:       OperationalStatusRetired,
			wantOperational: OperationalStatusRetired,
			wantMaintenance: MaintenanceStatusNone,
			wantWrites:      1,
		},
		{
			name:            "Org2 starts maintenance",
			seed:            seedStatusAtProvider,
			callerMSP:       Org2MSP,
			newStatus:       MaintenanceStatusInProgress,
			wantOperational: OperationalStatusServiceable,
			wantMaintenance: MaintenanceStatusInProgress,
			wantWrites:      2,
		},
		{
			name:            "Org2 pauses for parts",
			seed:            seedStatusInProgress,
			callerMSP:       Org2MSP,
			newStatus:       MaintenanceStatusAwaitingParts,
			wantOperational: OperationalStatusServiceable,
			wantMaintenance: MaintenanceStatusAwaitingParts,
			wantWrites:      1,
		},
		{
			name:            "Org2 resumes maintenance",
			seed:            seedStatusAwaitingParts,
			callerMSP:       Org2MSP,
			newStatus:       MaintenanceStatusInProgress,
			wantOperational: OperationalStatusServiceable,
			wantMaintenance: MaintenanceStatusInProgress,
			wantWrites:      2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}
			tt.seed(t, stub)

			before, err := readEngine(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}

			var previousRequest *MaintenanceRequest

			if before.ActiveMaintenanceRequestID != "" {
				key, err := maintenanceRequestKey(
					stub, before.ActiveMaintenanceRequestID,
				)
				if err != nil {
					t.Fatal(err)
				}

				previousRequest = new(MaintenanceRequest)
				found, err := getJSONState(
					stub, key, previousRequest,
				)
				if err != nil || !found {
					t.Fatalf("failed to load active request: %v", err)
				}
			}

			stub.writes = 0
			timestamp := statusTestTime().Format(time.RFC3339Nano)

			result, err := updateEngineStatus(
				stub,
				statusTestTime(),
				tt.callerMSP,
				"status-client",
				" engine-001 ",
				tt.newStatus,
				" Updated after inspection ",
				tt.evidenceHash,
			)
			if err != nil {
				t.Fatal(err)
			}

			expected := *before
			expected.OperationalStatus = tt.wantOperational
			expected.MaintenanceStatus = tt.wantMaintenance
			expected.StatusReason = "Updated after inspection"
			expected.StatusEvidenceHash = strings.ToLower(tt.evidenceHash)
			expected.UpdatedAt = timestamp
			expected.UpdatedBy = "status-client"

			if !reflect.DeepEqual(result, &expected) {
				t.Fatalf("unexpected engine result: %+v", result)
			}

			persisted, err := readEngine(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(persisted, &expected) {
				t.Fatal("persisted engine differs from expected engine")
			}

			if stub.writes != tt.wantWrites {
				t.Fatalf(
					"expected %d ledger writes, got %d",
					tt.wantWrites, stub.writes,
				)
			}

			// Verify that only IN_PROGRESS updates the request.
			if previousRequest != nil {
				key, err := maintenanceRequestKey(
					stub, previousRequest.RequestID,
				)
				if err != nil {
					t.Fatal(err)
				}

				var currentRequest MaintenanceRequest

				found, err := getJSONState(
					stub, key, &currentRequest,
				)
				if err != nil || !found {
					t.Fatalf("failed to retrieve request: %v", err)
				}

				expectedRequest := *previousRequest

				if tt.newStatus == MaintenanceStatusInProgress {
					expectedRequest.Status = RequestStatusInProgress
					expectedRequest.UpdatedAt = timestamp
				}

				if !reflect.DeepEqual(currentRequest, expectedRequest) {
					t.Fatalf(
						"unexpected maintenance request update: %+v",
						currentRequest,
					)
				}
			}
		})
	}
}

func TestUpdateEngineStatusRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name       string
		callerMSP  string
		engineID   string
		newStatus  string
		reason     string
		evidence   string
		wantPrefix string
	}{
		{
			"unauthorized organization",
			"Org3MSP", "ENGINE-001", "UNSERVICEABLE",
			"Inspection finding", "", "FORBIDDEN:",
		},
		{
			"empty engine ID",
			Org1MSP, " ", "UNSERVICEABLE",
			"Inspection finding", "", "VALIDATION_ERROR:",
		},
		{
			"invalid engine ID",
			Org1MSP, "bad id", "UNSERVICEABLE",
			"Inspection finding", "", "VALIDATION_ERROR:",
		},
		{
			"missing engine",
			Org1MSP, "ENGINE-999", "UNSERVICEABLE",
			"Inspection finding", "", "NOT_FOUND:",
		},
		{
			"unknown status",
			Org1MSP, "ENGINE-001", "UNKNOWN",
			"Inspection finding", "", "VALIDATION_ERROR:",
		},
		{
			"SERVICEABLE is forbidden",
			Org1MSP, "ENGINE-001", "SERVICEABLE",
			"Inspection finding", "", "VALIDATION_ERROR:",
		},
		{
			"REQUESTED is forbidden",
			Org1MSP, "ENGINE-001", MaintenanceStatusRequested,
			"Inspection finding", "", "VALIDATION_ERROR:",
		},
		{
			"COMPLETED is forbidden",
			Org1MSP, "ENGINE-001", MaintenanceStatusCompleted,
			"Inspection finding", "", "VALIDATION_ERROR:",
		},
		{
			"lowercase status",
			Org1MSP, "ENGINE-001", "unserviceable",
			"Inspection finding", "", "VALIDATION_ERROR:",
		},
		{
			"empty reason",
			Org1MSP, "ENGINE-001", "UNSERVICEABLE",
			" ", "", "VALIDATION_ERROR:",
		},
		{
			"invalid evidence hash",
			Org1MSP, "ENGINE-001", "UNSERVICEABLE",
			"Inspection finding", "invalid-hash", "VALIDATION_ERROR:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			seedStatusBase(t, stub)
			stub.writes = 0

			_, err := updateEngineStatus(
				stub,
				statusTestTime(),
				tt.callerMSP,
				"test-client",
				tt.engineID,
				tt.newStatus,
				tt.reason,
				tt.evidence,
			)

			if err == nil ||
				!strings.HasPrefix(err.Error(), tt.wantPrefix) {
				t.Fatalf("expected %s, got %v", tt.wantPrefix, err)
			}

			if stub.writes != 0 {
				t.Fatal("rejected status update modified ledger state")
			}
		})
	}
}

func TestUpdateEngineStatusRejectsInvalidWorkflow(t *testing.T) {
	tests := []struct {
		name       string
		seed       func(*testing.T, ledgerStub)
		callerMSP  string
		newStatus  string
		wantPrefix string
	}{
		{
			"Org2 cannot change status without custody",
			seedStatusBase,
			Org2MSP, "UNSERVICEABLE", "CONFLICT:",
		},
		{
			"Org2 cannot retire engine",
			seedStatusAtProvider,
			Org2MSP, OperationalStatusRetired, "FORBIDDEN:",
		},
		{
			"Org1 cannot retire with active request",
			seedTransferToMaintenance,
			Org1MSP, OperationalStatusRetired, "CONFLICT:",
		},
		{
			"Org1 cannot retire without custody",
			seedStatusAtProvider,
			Org1MSP, OperationalStatusRetired, "CONFLICT:",
		},
		{
			"Org1 cannot start maintenance",
			seedStatusAtProvider,
			Org1MSP, MaintenanceStatusInProgress, "FORBIDDEN:",
		},
		{
			"Org2 cannot start without custody",
			seedTransferToMaintenance,
			Org2MSP, MaintenanceStatusInProgress, "CONFLICT:",
		},
		{
			"cannot start maintenance twice",
			seedStatusInProgress,
			Org2MSP, MaintenanceStatusInProgress, "CONFLICT:",
		},
		{
			"cannot await parts before maintenance starts",
			seedStatusAtProvider,
			Org2MSP, MaintenanceStatusAwaitingParts, "CONFLICT:",
		},
		{
			"Org1 cannot pause maintenance",
			seedStatusInProgress,
			Org1MSP, MaintenanceStatusAwaitingParts, "FORBIDDEN:",
		},
		{
			"cannot pause twice",
			seedStatusAwaitingParts,
			Org2MSP, MaintenanceStatusAwaitingParts, "CONFLICT:",
		},
		{
			"cannot mark unserviceable twice",
			func(t *testing.T, stub ledgerStub) {
				engine := maintenanceTestEngine()
				engine.OperationalStatus = "UNSERVICEABLE"
				seedMaintenanceTestEngine(t, stub, engine)
			},
			Org1MSP, "UNSERVICEABLE", "CONFLICT:",
		},
		{
			"retirement is terminal",
			func(t *testing.T, stub ledgerStub) {
				engine := maintenanceTestEngine()
				engine.OperationalStatus = OperationalStatusRetired
				seedMaintenanceTestEngine(t, stub, engine)
			},
			Org1MSP, "UNSERVICEABLE", "CONFLICT:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			tt.seed(t, stub)
			stub.writes = 0

			_, err := updateEngineStatus(
				stub,
				statusTestTime(),
				tt.callerMSP,
				"test-client",
				"ENGINE-001",
				tt.newStatus,
				"Inspection finding",
				"",
			)

			if err == nil ||
				!strings.HasPrefix(err.Error(), tt.wantPrefix) {
				t.Fatalf("expected %s, got %v", tt.wantPrefix, err)
			}

			if stub.writes != 0 {
				t.Fatal("rejected status update modified ledger state")
			}
		})
	}
}

func TestUpdateEngineStatusRejectsInvalidActiveRequest(t *testing.T) {
	tests := []struct {
		name       string
		seed       func(*testing.T, ledgerStub)
		change     func(*testing.T, ledgerStub)
		newStatus  string
		wantPrefix string
	}{
		{
			name: "no active request ID",
			seed: seedStatusAtProvider,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestEngine(t, stub, func(e *Engine) {
					e.ActiveMaintenanceRequestID = ""
				})
			},
			newStatus:  MaintenanceStatusInProgress,
			wantPrefix: "CONFLICT:",
		},
		{
			name: "missing active request record",
			seed: seedStatusAtProvider,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestEngine(t, stub, func(e *Engine) {
					e.ActiveMaintenanceRequestID = "REQ-MISSING"
				})
			},
			newStatus:  MaintenanceStatusInProgress,
			wantPrefix: "NOT_FOUND:",
		},
		{
			name: "request belongs to another engine",
			seed: seedStatusAtProvider,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestRequest(t, stub, func(r *MaintenanceRequest) {
					r.EngineID = "ENGINE-002"
				})
			},
			newStatus:  MaintenanceStatusInProgress,
			wantPrefix: "CONFLICT:",
		},
		{
			name: "request assigned to wrong organization",
			seed: seedStatusAtProvider,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestRequest(t, stub, func(r *MaintenanceRequest) {
					r.AssignedToMSP = Org1MSP
				})
			},
			newStatus:  MaintenanceStatusInProgress,
			wantPrefix: "CONFLICT:",
		},
		{
			name: "request already in progress before start",
			seed: seedStatusAtProvider,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestRequest(t, stub, func(r *MaintenanceRequest) {
					r.Status = RequestStatusInProgress
				})
			},
			newStatus:  MaintenanceStatusInProgress,
			wantPrefix: "CONFLICT:",
		},
		{
			name: "request already completed",
			seed: seedStatusAtProvider,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestRequest(t, stub, func(r *MaintenanceRequest) {
					r.Status = RequestStatusCompleted
				})
			},
			newStatus:  MaintenanceStatusInProgress,
			wantPrefix: "CONFLICT:",
		},
		{
			name: "pause requires in-progress request",
			seed: seedStatusInProgress,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestRequest(t, stub, func(r *MaintenanceRequest) {
					r.Status = RequestStatusRequested
				})
			},
			newStatus:  MaintenanceStatusAwaitingParts,
			wantPrefix: "CONFLICT:",
		},
		{
			name: "resume requires in-progress request",
			seed: seedStatusAwaitingParts,
			change: func(t *testing.T, stub ledgerStub) {
				changeStatusTestRequest(t, stub, func(r *MaintenanceRequest) {
					r.Status = RequestStatusRequested
				})
			},
			newStatus:  MaintenanceStatusInProgress,
			wantPrefix: "CONFLICT:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			tt.seed(t, stub)
			tt.change(t, stub)
			stub.writes = 0

			_, err := updateEngineStatus(
				stub,
				statusTestTime(),
				Org2MSP,
				"maintenance-client",
				"ENGINE-001",
				tt.newStatus,
				"Maintenance status update",
				"",
			)

			if err == nil ||
				!strings.HasPrefix(err.Error(), tt.wantPrefix) {
				t.Fatalf("expected %s, got %v", tt.wantPrefix, err)
			}

			if stub.writes != 0 {
				t.Fatal("rejected update modified ledger state")
			}
		})
	}
}

func TestUpdateEngineStatusRejectsMissingTransactionMetadata(t *testing.T) {
	stub := &maintenanceWriteTrackingStub{
		testLedgerStub: newTestLedgerStub(),
	}

	seedStatusBase(t, stub)
	stub.writes = 0

	_, err := updateEngineStatus(
		stub,
		time.Time{},
		Org1MSP,
		"airline-client",
		"ENGINE-001",
		"UNSERVICEABLE",
		"Inspection finding",
		"",
	)
	if err == nil {
		t.Fatal("expected missing transaction timestamp error")
	}

	_, err = updateEngineStatus(
		stub,
		statusTestTime(),
		Org1MSP,
		" ",
		"ENGINE-001",
		"UNSERVICEABLE",
		"Inspection finding",
		"",
	)
	if err == nil {
		t.Fatal("expected missing client identity error")
	}

	if stub.writes != 0 {
		t.Fatal("invalid transaction metadata modified ledger state")
	}
}
