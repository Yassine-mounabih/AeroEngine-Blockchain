import re
from urllib.parse import quote

import streamlit as st

from api_client import ApiError
from engine_views import display_error


def maintenance_requests(api, organization):
    st.header("Maintenance Requests")

    if organization == "Org1MSP":
        st.caption(
            "Create maintenance requests and consult their progress."
        )

        create_tab, view_tab = st.tabs([
            "Create Request",
            "Consult Requests"
        ])

        with create_tab:
            create_request(api)

        with view_tab:
            consult_requests(api)

    else:
        st.caption(
            "Consult maintenance requests submitted by the airline."
        )

        consult_requests(api)


def create_request(api):
    st.subheader("New Maintenance Request")

    with st.form("create_maintenance_request"):

        col1, col2 = st.columns(2)

        engine_id = col1.text_input(
            "Engine ID *",
            max_chars=64
        )

        request_id = col2.text_input(
            "Request ID *",
            max_chars=64
        )

        reason = st.text_area("Maintenance reason *")

        work_scope = st.text_area(
            "Requested work scope *",
            help="Enter one maintenance task per line."
        )

        priority = st.selectbox(
            "Priority *",
            ["NORMAL", "HIGH", "AOG"]
        )

        evidence = st.text_area(
            "Supporting evidence hashes (optional)",
            help="Enter one SHA-256 hash per line."
        )

        st.caption(
            "AOG = Aircraft on Ground."
        )

        confirmed = st.checkbox(
            "I confirm the maintenance request information."
        )

        submitted = st.form_submit_button(
            "Submit maintenance request",
            use_container_width=True
        )

    if not submitted:
        return

    engine_id = engine_id.strip().upper()
    request_id = request_id.strip().upper()

    for value in [engine_id, request_id]:
        if not re.fullmatch(
            r"[A-Z0-9][A-Z0-9._-]{0,63}", value
        ):
            st.error("Enter valid engine and request IDs.")
            return

    tasks = [
        line.strip()
        for line in work_scope.splitlines()
        if line.strip()
    ]

    hashes = [
        line.strip().lower()
        for line in evidence.splitlines()
        if line.strip()
    ]

    if not reason.strip() or not tasks:
        st.error("A reason and work scope are required.")
        return

    if any(
        not re.fullmatch(r"[a-f0-9]{64}", value)
        for value in hashes
    ):
        st.error("Evidence hashes must be valid SHA-256 hashes.")
        return

    if not confirmed:
        st.warning("Confirm the information before submitting.")
        return

    payload = {
        "requestId": request_id,
        "reason": reason.strip(),
        "workScope": tasks,
        "priority": priority,
        "supportingEvidenceHashes": hashes
    }

    try:
        with st.spinner("Submitting maintenance request..."):
            result = api(
                "POST",
                f"/engines/{engine_id}/maintenance/request",
                payload
            )

        st.success(
            "Maintenance request successfully recorded on the blockchain."
        )

        st.json(result)

    except ApiError as error:
        display_error(error)


def consult_requests(api):
    st.subheader("Consult Maintenance Requests")

    with st.form("consult_maintenance_requests"):
        engine_id = st.text_input(
            "Engine ID",
            max_chars=64
        )

        submitted = st.form_submit_button("Search requests")

    if not submitted:
        return

    if not engine_id.strip():
        st.warning("Enter an engine ID.")
        return

    safe_id = quote(
        engine_id.strip().upper(),
        safe=""
    )

    try:
        requests = api(
            "GET",
            f"/engines/{safe_id}/maintenance/requests"
        )

        if not isinstance(requests, list):
            st.error("Unexpected maintenance requests response.")
            return

        if not requests:
            st.info("No maintenance requests found.")
            return

        col1, col2, col3, col4 = st.columns(4)

        col1.metric("Total requests", len(requests))

        col2.metric(
            "Requested",
            sum(r.get("status") == "REQUESTED" for r in requests)
        )

        col3.metric(
            "In progress",
            sum(r.get("status") == "IN_PROGRESS" for r in requests)
        )

        col4.metric(
            "Completed",
            sum(r.get("status") == "COMPLETED" for r in requests)
        )

        for request in requests:

            title = (
                f"{request.get('requestId')} | "
                f"{request.get('priority')} | "
                f"{request.get('status')}"
            )

            with st.expander(title):

                st.write("**Engine:**", request.get("engineId"))
                st.write("**Reason:**", request.get("reason"))
                st.write("**Priority:**", request.get("priority"))
                st.write("**Status:**", request.get("status"))
                st.write("**Requested at:**", request.get("requestedAt"))
                st.write("**Assigned to:**", request.get("assignedToMsp"))

                st.write("**Requested work:**")

                for task in request.get("workScope") or []:
                    st.write("-", task)

                with st.container():
                    st.caption("Full blockchain record")
                    st.json(request)

    except ApiError as error:
        display_error(error)
