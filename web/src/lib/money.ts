// Formats amounts from the API, which sends whole pence as strings. BigInt is
// used instead of Number, so large amounts can't lose precision.

const pencePattern = /^-?\d+$/;

/** Checks that a value from the API is a whole number of pence, as a string. */
export function isPence(value: unknown): value is string {
  return typeof value === "string" && pencePattern.test(value);
}

/**
 * Formats pence as pounds, such as "-1250" as "-£12.50".
 * With { absolute: true }, the sign is left out, for labels like "Money out".
 */
export function formatPence(pence: string, options: { absolute?: boolean } = {}): string {
  if (!isPence(pence)) {
    throw new Error("not a whole number of pence");
  }
  let value = BigInt(pence);
  const negative = value < 0n;
  if (negative) {
    value = -value;
  }
  const pounds = (value / 100n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  const remainder = (value % 100n).toString().padStart(2, "0");
  const sign = negative && !options.absolute ? "-" : "";
  return `${sign}£${pounds}.${remainder}`;
}
