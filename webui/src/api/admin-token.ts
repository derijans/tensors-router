export const adminTokenRequired = "admin_token_required";

export function adminTokenHeader(adminToken: string): Record<string, string> {
  return adminToken ? {"X-Router-Admin-Token": adminToken} : {};
}
