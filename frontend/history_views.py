import streamlit as st

from api_client import ApiError
from engine_views import display_error
from workflow_views import valid_id


def search_engine_id(form_key):

    with st.form(form_key):

        engine_id = st.text_input(
            "Engine ID *",
            max_chars=64
        )

        submitted = st.form_submit_button(
            "Search history",
            use_container_width=True
        )

    if not submitted:
        return None

    engine_id = engine_id.strip().upper()

    if not valid_id(engine_id):
        st.error("Enter a valid engine ID.")
        return None

    return engine_id


def engine_history(api):

    st.header("Engine History")

    st.caption(
        "Consult historical engine states and blockchain transactions."
    )

    engine_id = search_engine_id("engine_history_form")

    if engine_id is None:
        return

    try:

        with st.spinner("Retrieving engine history..."):

            history = api(
                "GET",
                f"/engines/{engine_id}/history"
            )

        if not isinstance(history, list):
            st.error("Unexpected engine history response.")
            return

        if not history:
            st.info("No historical transactions found.")
            return

        st.success("Engine history retrieved successfully.")

        col1, col2 = st.columns(2)

        col1.metric("Historical entries", len(history))
        col2.metric("Engine ID", engine_id)

        rows = []

        for entry in history:

            value = entry.get("value") or {}

            rows.append({
                "Timestamp": entry.get("timestamp"),
                "Operational status": value.get("operationalStatus"),
                "Maintenance status": value.get("maintenanceStatus"),
                "Custodian": value.get("custodianMsp"),
                "Reason": value.get("statusReason"),
                "Deleted": entry.get("isDelete", False),
                "Transaction ID": entry.get("txId")
            })

        st.subheader("Engine state evolution")

        st.dataframe(
            rows,
            use_container_width=True,
            hide_index=True
        )

        st.subheader("Blockchain transaction details")

        for index, entry in enumerate(history):

            value = entry.get("value") or {}

            title = (
                f"{entry.get('timestamp', 'Unknown date')} | "
                f"{value.get('maintenanceStatus', 'Unknown status')}"
            )

            with st.expander(title):

                st.write(
                    "**Transaction ID:**",
                    entry.get("txId")
                )

                st.write(
                    "**Timestamp:**",
                    entry.get("timestamp")
                )

                st.write(
                    "**Deleted:**",
                    entry.get("isDelete", False)
                )

                if value:

                    st.write(
                        "**Operational status:**",
                        value.get("operationalStatus")
                    )

                    st.write(
                        "**Maintenance status:**",
                        value.get("maintenanceStatus")
                    )

                    st.write(
                        "**Custodian:**",
                        value.get("custodianMsp")
                    )

                    st.write(
                        "**Updated by:**",
                        value.get("updatedBy")
                    )

                    st.write(
                        "**Status reason:**",
                        value.get("statusReason")
                    )

                st.caption("Full historical ledger entry")
                st.json(entry)

    except ApiError as error:
        display_error(error)


def maintenance_history(api):

    st.header("Maintenance History")

    st.caption(
        "Consult completed maintenance interventions and evidence."
    )

    engine_id = search_engine_id("maintenance_history_form")

    if engine_id is None:
        return

    try:

        with st.spinner("Retrieving maintenance history..."):

            records = api(
                "GET",
                f"/engines/{engine_id}/maintenance"
            )

        if not isinstance(records, list):
            st.error("Unexpected maintenance history response.")
            return

        if not records:
            st.info("No completed maintenance records found.")
            return

        col1, col2, col3 = st.columns(3)

        col1.metric(
            "Maintenance records",
            len(records)
        )

        col2.metric(
            "Serviceable outcomes",
            sum(
                record.get("outcome") == "SERVICEABLE"
                for record in records
            )
        )

        col3.metric(
            "Unserviceable outcomes",
            sum(
                record.get("outcome") == "UNSERVICEABLE"
                for record in records
            )
        )

        rows = []

        for record in records:

            rows.append({
                "Record ID": record.get("recordId"),
                "Request ID": record.get("requestId"),
                "Maintenance type": record.get("maintenanceType"),
                "Technician": record.get("technicianReference"),
                "Outcome": record.get("outcome"),
                "Completed at": record.get("workCompletedAt"),
                "Recorded at": record.get("recordedAt"),
                "Provider": record.get("providerMsp")
            })

        st.dataframe(
            rows,
            use_container_width=True,
            hide_index=True
        )

        st.subheader("Maintenance intervention details")

        for record in records:

            title = (
                f"{record.get('recordId')} | "
                f"{record.get('maintenanceType')} | "
                f"{record.get('outcome')}"
            )

            with st.expander(title):

                st.write(
                    "**Maintenance request:**",
                    record.get("requestId")
                )

                st.write(
                    "**Technician:**",
                    record.get("technicianReference")
                )

                st.write(
                    "**Work order:**",
                    record.get("workOrderReference")
                )

                st.write("**Findings:**")
                st.write(record.get("findings"))

                st.write("**Actions performed:**")
                st.write(record.get("actionsPerformed"))

                st.write("**Parts replaced:**")

                parts = record.get("partsReplaced") or []

                if parts:
                    st.dataframe(parts, hide_index=True)
                else:
                    st.caption("No replaced parts recorded.")

                st.write(
                    "**Flight minutes:**",
                    record.get("flightMinutesAtMaintenance")
                )

                st.write(
                    "**Flight cycles:**",
                    record.get("flightCyclesAtMaintenance")
                )

                st.write(
                    "**Work completed at:**",
                    record.get("workCompletedAt")
                )

                st.write(
                    "**Recorded on blockchain at:**",
                    record.get("recordedAt")
                )

                st.write("**Evidence hashes:**")

                for evidence in record.get("evidenceHashes") or []:
                    st.code(evidence)

                st.write("**Regulatory references:**")

                for reference in record.get("regulatoryReferences") or []:
                    st.write(reference)

                st.write(
                    "**Transaction ID:**",
                    record.get("transactionId")
                )

                st.write(
                    "**Recorded by:**",
                    record.get("recordedBy")
                )

                st.caption("Full blockchain maintenance record")
                st.json(record)

    except ApiError as error:
        display_error(error)
