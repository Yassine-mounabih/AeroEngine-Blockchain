import re
from datetime import datetime, timezone

import streamlit as st

from api_client import ApiError
from engine_views import display_error
from workflow_views import valid_id


def clean_lines(value):
    return [
        line.strip()
        for line in value.splitlines()
        if line.strip()
    ]


def record_maintenance(api, organization):

    st.header("Record Maintenance")

    if organization != "Org2MSP":
        st.error("Only the maintenance company can record maintenance.")
        return

    st.caption(
        "Record completed aircraft engine maintenance on the blockchain."
    )

    st.info(
        "The engine must be in Org2 custody and its "
        "maintenance status must be IN_PROGRESS."
    )

    with st.form("record_maintenance_form"):

        st.subheader("Maintenance identification")

        col1, col2 = st.columns(2)

        engine_id = col1.text_input("Engine ID *", max_chars=64)
        request_id = col2.text_input("Maintenance request ID *", max_chars=64)

        record_id = col1.text_input("Maintenance record ID *", max_chars=64)
        work_order = col2.text_input("Work order reference *")

        technician = col1.text_input("Technician reference *")
        maintenance_type = col2.text_input("Maintenance type *")

        st.subheader("Maintenance intervention")

        findings = st.text_area(
            "Findings *",
            max_chars=1000
        )

        actions = st.text_area(
            "Actions performed *",
            max_chars=1000
        )

        st.subheader("Replaced parts")

        parts_text = st.text_area(
            "Parts replaced (optional)",
            help=(
                "One part per line: part number | removed serial | "
                "installed serial. Leave serial numbers empty "
                "if not applicable."
            ),
            placeholder="FILTER-001 | OLD-001 | NEW-001"
        )

        st.subheader("Flight metrics")

        col1, col2 = st.columns(2)

        flight_minutes = col1.number_input(
            "Flight minutes at maintenance *",
            min_value=0,
            value=0,
            step=1
        )

        flight_cycles = col2.number_input(
            "Flight cycles at maintenance *",
            min_value=0,
            value=0,
            step=1
        )

        st.caption(
            "Flight metrics cannot be lower than the "
            "engine's previous recorded values."
        )

        st.subheader("Maintenance completion")

        outcome = st.selectbox(
            "Maintenance outcome *",
            ["SERVICEABLE", "UNSERVICEABLE"]
        )

        now = datetime.now(timezone.utc)

        col1, col2 = st.columns(2)

        completed_date = col1.date_input(
            "Work completion date (UTC) *",
            value=now.date(),
            max_value=now.date()
        )

        completed_time = col2.time_input(
            "Work completion time (UTC) *",
            value=now.time().replace(
                second=0,
                microsecond=0
            )
        )

        st.subheader("Evidence and references")

        evidence = st.text_area(
            "Evidence SHA-256 hashes (optional)",
            help="Enter one hash per line."
        )

        references = st.text_area(
            "Regulatory references (optional)",
            help="Enter one reference per line.",
            placeholder="AMM 79-00-00"
        )

        st.warning(
            "Recording maintenance completes the active request. "
            "The engine remains in maintenance company custody "
            "until a separate custody transfer is performed."
        )

        confirmed = st.checkbox(
            "I confirm that the maintenance information is correct."
        )

        submitted = st.form_submit_button(
            "Record maintenance",
            use_container_width=True
        )

    if not submitted:
        return

    engine_id = engine_id.strip().upper()
    request_id = request_id.strip().upper()
    record_id = record_id.strip().upper()

    if not all(
        valid_id(value)
        for value in [engine_id, request_id, record_id]
    ):
        st.error("Enter valid engine, request and record IDs.")
        return

    required = [
        work_order,
        technician,
        maintenance_type,
        findings,
        actions
    ]

    if not all(value.strip() for value in required):
        st.error("Complete all required maintenance fields.")
        return

    if any(len(value.strip()) > 1000 for value in required):
        st.error("Maintenance text fields cannot exceed 1000 characters.")
        return

    parts = []

    for line in clean_lines(parts_text):

        values = [
            value.strip()
            for value in line.split("|")
        ]

        if len(values) != 3 or not values[0]:
            st.error(
                "Each replaced part must follow this format: "
                "part number | removed serial | installed serial"
            )
            return

        if any(len(value) > 1000 for value in values):
            st.error("Part information is too long.")
            return

        parts.append({
            "partNumber": values[0],
            "removedSerialNumber": values[1],
            "installedSerialNumber": values[2]
        })

    hashes = [
        value.lower()
        for value in clean_lines(evidence)
    ]

    if any(
        not re.fullmatch(r"[a-f0-9]{64}", value)
        for value in hashes
    ):
        st.error("Evidence hashes must be valid SHA-256 hashes.")
        return

    completed_at = datetime.combine(
        completed_date,
        completed_time,
        tzinfo=timezone.utc
    )

    if completed_at > datetime.now(timezone.utc):
        st.error("Work completion time cannot be in the future.")
        return

    if not confirmed:
        st.warning("Confirm the maintenance information.")
        return

    payload = {
        "recordId": record_id,
        "requestId": request_id,
        "technicianReference": technician.strip(),
        "workOrderReference": work_order.strip(),
        "maintenanceType": maintenance_type.strip(),
        "findings": findings.strip(),
        "actionsPerformed": actions.strip(),
        "partsReplaced": parts,
        "flightMinutesAtMaintenance": int(flight_minutes),
        "flightCyclesAtMaintenance": int(flight_cycles),
        "outcome": outcome,
        "workCompletedAt": completed_at.isoformat().replace(
            "+00:00", "Z"
        ),
        "evidenceHashes": hashes,
        "regulatoryReferences": clean_lines(references)
    }

    try:

        with st.spinner("Submitting maintenance record..."):

            result = api(
                "POST",
                f"/engines/{engine_id}/maintenance",
                payload
            )

        st.success("Maintenance successfully recorded on the blockchain.")

        st.json(result)

    except ApiError as error:
        display_error(error)
