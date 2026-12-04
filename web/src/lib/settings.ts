// Server settings. Only server code may import this file, including
// proxy.ts, Route Handlers and Server Components.

export type Settings = {
  /** The only address this app accepts requests on, such as http://127.0.0.1:3000. */
  appOrigin: string;
  /** The Go API's address. Requests are only ever sent here. */
  apiOrigin: string;
};

const loopback = "127.0.0.1";

/**
 * Checks that a setting is an http address on 127.0.0.1, with only a port
 * after it, and returns it in the same form browsers use for Origin.
 */
export function loopbackOrigin(name: string, value: string): string {
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error(`${name} must look like http://${loopback}:3000`);
  }
  if (url.protocol !== "http:" || url.hostname !== loopback || value !== url.origin) {
    throw new Error(`${name} must look like http://${loopback}:3000, with no path or trailing slash`);
  }
  return url.origin;
}

/** Reads the settings, using local defaults. There are no secrets here. */
export function loadSettings(env: Record<string, string | undefined> = process.env): Settings {
  return {
    appOrigin: loopbackOrigin("APP_ORIGIN", env.APP_ORIGIN || `http://${loopback}:3000`),
    apiOrigin: loopbackOrigin("API_ORIGIN", env.API_ORIGIN || `http://${loopback}:8080`),
  };
}
