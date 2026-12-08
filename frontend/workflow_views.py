import re
from urllib.parse import quote

import streamlit as st

from api_client import ApiError
from engine_views import display_error


def valid_id(value):
    return bool(
        re.fullmatch(
            r"[A-Z0-9][A-Z0-9._-]{0,63}",
            value
        )
    )


def transfer_engine(api, organization):
    st.header("Transfer Engine")
    st.caption("Transfer physical custody between organizations.")

    if organization == "Org1MSP":
        target = "Org2MSP"
        source_name = "Airline Company"
        target_name = "Maintenance Company"
        reference_label = "Active maintenance request ID *"

        st.info(
            "An active maintenance request is required "
            "before transferring an engine to maintenance."
        )

    elif organization == "Org2MSP":
        target = "Org1MSP"
        source_name = "Maintenance Company"
        target_name = "Airline Company"
        reference_label = "Completed maintenance record ID *"

        st.info(
            "Maintenance must be completed before "
            "returning engine custody to the airline."
        )

    else:
        st.error("Unauthorized organization.")
        return

    col1, col2 = st.columns(2)

    col1.metric("Transfer from", source_name)
    col2.metric("Transfer to", target_name)

    with st.form("transfer_engine_form"):

        engine_id = st.text_input(
            "Engine ID *",
            max_chars=64
        )

        reference_id = st.text_input(
            reference_label,
            max_chars=64
        )

        st.caption(
            "Custody transfer does not change legal ownership."
        )

        confirmed = st.checkbox(
            "I confirm this engine custody transfer."
        )

        submitted = st.form_submit_button(
            "Transfer engine custody",
            use_container_width=True
        )

    if not submitted:
        return

    engine_id = engine_id.strip().upper()
    reference_id = reference_id.strip().upper()

    if not valid_id(engine_id) or not valid_id(reference_id):
        st.error("Enter valid engine and reference IDs.")
        return

    if not confirmed:
        st.warning("Confirm the custody transfer.")
        return

    payload = {
        "targetMsp": target,
        "referenceId": reference_id
    }

    try:
        with st.spinner("Submitting custody transfer..."):
            result = api(
                "POST",
                f"/engines/{engine_id}/transfer",
                payload
            )

        st.success("Engine custody successfully transferred.")
        st.json(result)

    except ApiError as error:
        display_error(error)


def update_engine_status(api, organization):
    st.header("Update Engine Status")

    st.caption(
        "Update the operational condition or maintenance workflow."
    )

    if organization == "Org1MSP":
        statuses = [
            "UNSERVICEABLE",
            "RETIRED"
        ]

        st.info(
            "The airline can mark an engine unserviceable "
            "or retire it, subject to custody and workflow rules."
        )

    elif organization == "Org2MSP":
        statuses = [
            "IN_PROGRESS",
            "AWAITING_PARTS",
            "UNSERVICEABLE"
        ]

        st.info(
            "The maintenance company can start or resume work, "
            "wait for parts, or mark an engine unserviceable."
        )

    else:
        st.error("Unauthorized organization.")
        return

    with st.form("update_engine_status_form"):

        engine_id = st.text_input(
            "Engine ID *",
            max_chars=64
        )

        new_status = st.selectbox(
            "New status *",
            statuses
        )

        reason = st.text_area(
            "Reason for status change *"
        )

        evidence_hash = st.text_input(
            "Evidence SHA-256 hash (optional)",
            max_chars=64
        )

        st.warning(
            "Retirement is permanent. Maintenance completion "
            "must use the Record Maintenance operation."
        )

        confirmed = st.checkbox(
            "I confirm this engine status update."
        )

        submitted = st.form_submit_button(
            "Update engine status",
            use_container_width=True
        )

    if not submitted:
        return

    engine_id = engine_id.strip().upper()
    evidence_hash = evidence_hash.strip().lower()

    if not valid_id(engine_id):
        st.error("Enter a valid engine ID.")
        return

    if not reason.strip():
        st.error("A reason for the status change is required.")
        return

    if evidence_hash and not re.fullmatch(
        r"[a-f0-9]{64}", evidence_hash
    ):
        st.error("Enter a valid SHA-256 hash.")
        return

    if not confirmed:
        st.warning("Confirm the status update.")
        return

    payload = {
        "newStatus": new_status,
        "reason": reason.strip(),
        "evidenceHash": evidence_hash
    }

    try:
        with st.spinner("Submitting status update..."):
            result = api(
                "PATCH",
                f"/engines/{engine_id}/status",
                payload
            )

        st.success("Engine status successfully updated.")
        st.json(result)

    except ApiError as error:
        display_error(error)
