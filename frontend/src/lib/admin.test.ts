import { describe, it, expect } from "vitest";
import { canEditModule } from "./admin";

describe("canEditModule", () => {
  it("admin returns true for any module including gestao and future ones", () => {
    expect(canEditModule({ gestao: "admin" }, "almoco")).toBe(true);
    expect(canEditModule({ gestao: "admin" }, "atendimento")).toBe(true);
    expect(canEditModule({ gestao: "admin" }, "gestao")).toBe(true);
    expect(canEditModule({ gestao: "admin" }, "future-module")).toBe(true);
  });

  it("delegador returns true only for owned non-gestao modules", () => {
    expect(
      canEditModule({ gestao: "delegador", almoco: "voluntario" }, "almoco"),
    ).toBe(true);
  });

  it("delegador out-of-scope module returns false", () => {
    expect(
      canEditModule(
        { gestao: "delegador", almoco: "voluntario" },
        "atendimento",
      ),
    ).toBe(false);
  });

  it("delegador cannot propagate gestao (BR-ACL-011 exception)", () => {
    expect(canEditModule({ gestao: "delegador" }, "gestao")).toBe(false);
  });

  it("user without gestao returns false everywhere", () => {
    expect(canEditModule({ almoco: "voluntario" }, "almoco")).toBe(false);
    expect(canEditModule({}, "almoco")).toBe(false);
  });

  it("empty module string returns false", () => {
    expect(canEditModule({ gestao: "admin" }, "")).toBe(false);
    expect(
      canEditModule({ gestao: "delegador", almoco: "voluntario" }, ""),
    ).toBe(false);
  });
});
