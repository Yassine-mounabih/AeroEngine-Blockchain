import requests


class ApiError(Exception):
    def __init__(self, status, code, message):
        super().__init__(message)
        self.status = status
        self.code = code
        self.message = message


def api_request(base_url, token, method, path, payload=None):
    method = method.upper()

    headers = {
        "Authorization": f"Bearer {token}",
        "Accept": "application/json"
    }

    try:
        response = requests.request(
            method,
            f"{base_url.rstrip('/')}{path}",
            headers=headers,
            json=payload,
            timeout=15 if method == "GET" else 100
        )

    except requests.RequestException as exc:
        message = "Unable to communicate with the backend."

        if method != "GET":
            message += " Verify the ledger before retrying."

        raise ApiError(
            0,
            "BACKEND_UNAVAILABLE",
            message
        ) from exc

    try:
        result = response.json()

    except ValueError as exc:
        raise ApiError(
            response.status_code,
            "INVALID_RESPONSE",
            "The backend returned an invalid response."
        ) from exc

    if not isinstance(result, dict):
        raise ApiError(
            response.status_code,
            "INVALID_RESPONSE",
            "Unexpected backend response."
        )

    if not response.ok:
        error = result.get("error", {})

        if isinstance(error, dict):
            code = error.get("code", "API_ERROR")
            message = error.get("message", "Request failed.")
        else:
            code = "API_ERROR"
            message = str(error)

        raise ApiError(response.status_code, code, message)

    if "data" not in result:
        raise ApiError(
            response.status_code,
            "INVALID_RESPONSE",
            "The response does not contain blockchain data."
        )

    return result["data"]
