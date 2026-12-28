import { describe, expect, it } from "vitest";
import { qrCode } from "@/account/qr";
import { sha256 } from "./support/hash";

const ADDRESS =
  "otpauth://totp/example.com:kiba?algorithm=SHA1&digits=6&issuer=example.com&period=30&secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP";

function draw(text: string): string {
  return qrCode(text)
    .map((row) => row.map((dark) => (dark ? "1" : "0")).join(""))
    .join("\n");
}

// The codes of the library "qrcode" 8 of Python, with the correction M.
describe("qrCode", () => {
  it("draws the smallest code", () => {
    expect(draw("dxd").split("\n")).toEqual([
      "111111100110001111111",
      "100000101101101000001",
      "101110100001001011101",
      "101110100110101011101",
      "101110101110101011101",
      "100000100000101000001",
      "111111101010101111111",
      "000000000001100000000",
      "101010100101000010010",
      "111110010010001001101",
      "111010100000100010111",
      "010110000100001000010",
      "101100100110101010011",
      "000000001011010100011",
      "111111100111011100111",
      "100000100101110111001",
      "101110101101011100101",
      "101110100110001000110",
      "101110101010100010001",
      "100000100000001000110",
      "111111101100101010111",
    ]);
  });

  it.each([
    [8, ADDRESS, "5fa361cd3dc6005dc70bde32bf0af2b896374dae730e0803f36488c8b2999d97"],
    [
      10,
      `${ADDRESS}&note=${"x".repeat(60)}`,
      "5fbd038c69da2aed8e97c27062f99263173477ff0bbdaef6935fa481645d246d",
    ],
    [
      13,
      `${ADDRESS}&note=${"x".repeat(190)}`,
      "f6c639a194d32f13a48af903eec6a875a31fcb46ee1bd27893c6dc38a90f15bc",
    ],
  ])("draws a code of version %i", (version, text, hash) => {
    const code = draw(text);
    expect(code.indexOf("\n")).toBe(17 + 4 * version);
    expect(sha256(code)).toBe(hash);
  });

  it("refuses a text that is too long", () => {
    expect(() => qrCode("x".repeat(1000))).toThrow("too long");
  });
});
