import { createClient } from "./api/client";
import { createHooks } from "./api/hooks";

// The CSRF token of the current session. The server changes it at login, so
// refreshCsrf runs at start and after every login and logout.
let csrfToken = "";

// ./api/* is generated from the Go routes by "aemeath dev --ts-out web/src/api"
// (or "aemeath ts --out web/src/api"); do not edit those files by hand.
export const client = createClient({
  baseUrl: "",
  headers: (): Record<string, string> => (csrfToken ? { "X-CSRF-Token": csrfToken } : {}),
});

export const hooks = createHooks(client);

export async function refreshCsrf(): Promise<void> {
  csrfToken = (await client.getApiCsrf()).token;
}
