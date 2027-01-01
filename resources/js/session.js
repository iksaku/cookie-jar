export function isSessionExpired(response) {
    return (
        response?.status === 401 ||
        response?.status === 419 ||
        (response?.status === 403 &&
            response.headers?.["x-csrf-error"] === "token-mismatch")
    );
}
