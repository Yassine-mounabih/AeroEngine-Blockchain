import re
from datetime import date
from urllib.parse import quote

import streamlit as st

from api_client import ApiError


def display_error(error):
    if error.code == "FABRIC_UNAVAILABLE":
        st.warning(error.message)
    else:
        st.error(f"{error.code}: {error.message}")


def engine_registry(api):
    st.header("Engine Registry")
    st.caption("Consult aircraft engines registered on the blockchain.")

    st.button("Refresh registry", key="refresh_registry")

    try:
        engines = api("GET", "/engines")

        if not isinstance(engines, list):
            st.error("Unexpected engine registry response.")
            return

        if not engines:
            st.info("No engines are registered.")
        else:
            col1, col2, col3, col4 = st.columns(4)

            col1.metric("Total engines", len(engines))

            col2.metric(
                "Serviceable",
                sum(
                    e["operationalStatus"] == "SERVICEABLE"
                    for e in engines
                )
            )

            col3.metric(
                "Unserviceable",
                sum(
                    e["operationalStatus"] == "UNSERVICEABLE"
                    for e in engines
                )
            )

            col4.metric(
                "Retired",
                sum(
                    e["operationalStatus"] == "RETIRED"
                    for e in engines
                )
            )

            fields = [
                "engineId",
                "manufacturer",
                "model",
                "serialNumber",
                "operationalStatus",
                "maintenanceStatus",
                "custodianMsp",
                "location"
            ]

            rows = [
                {field: engine.get(field, "") for field in fields}
                for engine in engines
            ]

            st.dataframe(
                rows,
                use_container_width=True,
                hide_index=True
            )

    except ApiError as error:
        display_error(error)

    st.divider()
    st.subheader("Search for an engine")

    with st.form("search_engine"):
        engine_id = st.text_input("Engine ID")
        search = st.form_submit_button("Search")

    if search:
        if not engine_id.strip():
            st.warning("Enter an engine ID.")
            return

        try:
            safe_id = quote(engine_id.strip(), safe="")
            engine = api("GET", f"/engines/{safe_id}")

            st.success("Engine found.")

            col1, col2, col3 = st.columns(3)

            col1.metric(
                "Operational status",
                engine.get("operationalStatus", "Unknown")
            )

            col2.metric(
                "Maintenance status",
                engine.get("maintenanceStatus", "Unknown")
            )

            col3.metric(
                "Custodian",
                engine.get("custodianMsp", "Unknown")
            )

            st.subheader("Engine details")
            st.json(engine)

        except ApiError as error:
            display_error(error)


def register_engine(api):
    st.header("Register Engine")
    st.caption("Register a new aircraft engine as the airline company.")

    with st.form("register_engine_form"):

        st.subheader("Engine identification")

        col1, col2 = st.columns(2)

        engine_id = col1.text_input("Engine ID *", max_chars=64)
        serial_number = col2.text_input("Serial number *")

        manufacturer = col1.text_input("Manufacturer *")
        model = col2.text_input("Model *")

        manufacture_date = col1.date_input(
            "Manufacture date *",
            value=None,
            min_value=date(1900, 1, 1),
            max_value=date.today()
        )

        location = col2.text_input("Location")

        st.subheader("Aircraft assignment")

        col1, col2 = st.columns(2)

        aircraft_msn = col1.text_input("Aircraft MSN")
        aircraft_registration = col2.text_input(
            "Aircraft registration"
        )

        st.subheader("Flight history")

        col1, col2 = st.columns(2)

        flight_minutes = col1.number_input(
            "Total flight minutes *",
            min_value=0,
            value=0,
            step=1
        )

        flight_cycles = col2.number_input(
            "Total flight cycles *",
            min_value=0,
            value=0,
            step=1
        )

        st.subheader("Initial operational status")

        operational_status = st.selectbox(
            "Operational status *",
            ["SERVICEABLE", "UNSERVICEABLE"]
        )

        reason = st.text_area("Status reason")

        evidence_hash = st.text_input(
            "Evidence SHA-256 hash (optional)",
            max_chars=64
        )

        st.caption("* Required fields")

        confirmed = st.checkbox(
            "I confirm that the engine information is correct."
        )

        submitted = st.form_submit_button(
            "Register engine",
            use_container_width=True
        )

    if not submitted:
        return

    required = [
        engine_id,
        serial_number,
        manufacturer,
        model
    ]

    if not all(value.strip() for value in required):
        st.error("Complete all required fields.")
        return

    if manufacture_date is None:
        st.error("Select the manufacture date.")
        return

    if bool(aircraft_msn.strip()) != bool(
        aircraft_registration.strip()
    ):
        st.error(
            "Aircraft MSN and registration must be supplied together."
        )
        return

    if operational_status == "UNSERVICEABLE" and not reason.strip():
        st.error("A reason is required for an unserviceable engine.")
        return

    if evidence_hash and not re.fullmatch(
        r"[a-fA-F0-9]{64}", evidence_hash
    ):
        st.error("The evidence hash must contain 64 hexadecimal characters.")
        return

    if not confirmed:
        st.warning("Confirm the engine information before submitting.")
        return

    payload = {
        "engineId": engine_id.strip().upper(),
        "manufacturer": manufacturer.strip(),
        "model": model.strip(),
        "serialNumber": serial_number.strip().upper(),
        "aircraftMsn": aircraft_msn.strip(),
        "aircraftRegistration": aircraft_registration.strip(),
        "manufactureDate": manufacture_date.isoformat(),
        "totalFlightMinutes": int(flight_minutes),
        "totalFlightCycles": int(flight_cycles),
        "operationalStatus": operational_status,
        "location": location.strip(),
        "statusReason": reason.strip(),
        "statusEvidenceHash": evidence_hash.lower()
    }

    try:
        with st.spinner("Submitting engine registration..."):
            engine = api("POST", "/engines", payload)

        st.success("Engine successfully registered on the blockchain.")
        st.json(engine)

    except ApiError as error:
        display_error(error)
