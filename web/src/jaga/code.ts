/**
 * The pair code from /pair/<code> (D-194): "ABCDE-FGHJK" in Crockford
 * base32, case and dashes ignored, O read as 0 and I/L as 1. Anything else
 * is "" (the page then says the link is not valid); the server checks again.
 */
export function parseCode(s: string): string {
  const c = s
    .toUpperCase()
    .replace(/[-\s]/g, '')
    .replace(/O/g, '0')
    .replace(/[IL]/g, '1')
  return /^[0-9A-HJKMNP-TV-Z]{10}$/.test(c) ? `${c.slice(0, 5)}-${c.slice(5)}` : ''
}
