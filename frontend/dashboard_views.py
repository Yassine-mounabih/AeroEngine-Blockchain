import streamlit as st
import pandas as pd

from api_client import ApiError
from engine_views import display_error


def dashboard_statistics(api, health, organization):

    st.divider()
    st.subheader("Fleet Overview")

    if health.get("blockchain") != "connected":
        st.warning(
            "Fleet statistics are unavailable until "
            "the blockchain connection is established."
        )
        return

    try:
        engines = api("GET", "/engines")

    except ApiError as error:
        display_error(error)
        return

    if not isinstance(engines, list):
        st.error("Unexpected engine registry response.")
        return

    if not engines:
        st.info("No engines have been registered.")
        return

    df = pd.DataFrame(engines)

    total = len(engines)

    operational = {
        status: sum(
            e.get("operationalStatus") == status
            for e in engines
        )
        for status in [
            "SERVICEABLE",
            "UNSERVICEABLE",
            "RETIRED"
        ]
    }

    maintenance = {
        status: sum(
            e.get("maintenanceStatus") == status
            for e in engines
        )
        for status in [
            "NONE",
            "REQUESTED",
            "AWAITING_MAINTENANCE_START",
            "IN_PROGRESS",
            "AWAITING_PARTS",
            "COMPLETED"
        ]
    }

    active_requests = sum(
        bool(e.get("activeMaintenanceRequestId"))
        for e in engines
    )

    in_maintenance = sum(
        e.get("maintenanceStatus") in [
            "AWAITING_MAINTENANCE_START",
            "IN_PROGRESS",
            "AWAITING_PARTS"
        ]
        and e.get("custodianMsp") == "Org2MSP"
        for e in engines
    )

    org1_custody = sum(
        e.get("custodianMsp") == "Org1MSP"
        for e in engines
    )

    org2_custody = sum(
        e.get("custodianMsp") == "Org2MSP"
        for e in engines
    )

    col1, col2, col3, col4 = st.columns(4)

    col1.metric("Registered engines", total)

    col2.metric(
        "Serviceable",
        operational["SERVICEABLE"]
    )

    col3.metric(
        "Unserviceable",
        operational["UNSERVICEABLE"]
    )

    col4.metric(
        "Retired",
        operational["RETIRED"]
    )

    col1, col2, col3, col4 = st.columns(4)

    col1.metric("Under maintenance", in_maintenance)
    col2.metric("Active requests", active_requests)
    col3.metric("Airline custody", org1_custody)
    col4.metric("Maintenance custody", org2_custody)

    st.divider()

    col1, col2 = st.columns(2)

    with col1:
        st.subheader("Operational status")

        chart = pd.DataFrame({
            "Status": list(operational.keys()),
            "Engines": list(operational.values())
        })

        st.bar_chart(
            chart,
            x="Status",
            y="Engines",
            color="#2563eb"
        )

    with col2:
        st.subheader("Maintenance workflow")

        chart = pd.DataFrame({
            "Status": list(maintenance.keys()),
            "Engines": list(maintenance.values())
        })

        st.bar_chart(
            chart,
            x="Status",
            y="Engines",
            color="#f59e0b"
        )

    st.divider()

    st.subheader("Engine custody distribution")

    custody = pd.DataFrame({
        "Organization": [
            "Airline Company",
            "Maintenance Company"
        ],
        "Engines": [
            org1_custody,
            org2_custody
        ]
    })

    st.bar_chart(
        custody,
        x="Organization",
        y="Engines"
    )

    st.subheader("Engines under your custody")

    owned = [
        e for e in engines
        if e.get("custodianMsp") == organization
    ]

    if not owned:
        st.info("No engines currently under your custody.")

    else:
        fields = [
            "engineId",
            "manufacturer",
            "model",
            "operationalStatus",
            "maintenanceStatus",
            "activeMaintenanceRequestId",
            "location"
        ]

        rows = [
            {
                field: engine.get(field, "")
                for field in fields
            }
            for engine in owned
        ]

        st.dataframe(
            rows,
            hide_index=True,
            use_container_width=True
        )

    st.caption(
        "Statistics are calculated from engine records "
        "returned by Hyperledger Fabric."
    )

    st.button("Refresh dashboard", key="refresh_dashboard")
