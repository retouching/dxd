/** Where a program sends its files with an API key. The address of the API can be a path of this site, which a program cannot use. */
export function uploadAddress(api: string): string {
  return new URL(`${api}/v1/uploads`, window.location.href).href;
}
