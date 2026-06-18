import { describe, it, expect, vi } from "vitest";
import { render } from "@testing-library/svelte";
import UserRoleControl from "./UserRoleControl.svelte";
import type { UserDoc } from "$lib/types";

const noop = vi.fn();

function makeUser(roles: Record<string, string> = {}): UserDoc {
  return {
    uid: "u1",
    displayName: "Test",
    email: "test@test.com",
    photoURL: "",
    createdAt: "2026-01-01T00:00:00Z",
    lastLoginAt: "2026-01-01T00:00:00Z",
    roles,
  };
}

const adminViewer = { gestao: "admin", almoco: "membro" };

describe("UserRoleControl", () => {
  it("renders three selects", () => {
    const { container } = render(UserRoleControl, {
      props: {
        user: makeUser(),
        viewerRoles: adminViewer,
        canEdit: true,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onGestaoChange: noop,
      },
    });
    expect(container.querySelectorAll("select").length).toBe(3);
  });

  it("all selects disabled when canEdit=false", () => {
    const { container } = render(UserRoleControl, {
      props: {
        user: makeUser(),
        viewerRoles: adminViewer,
        canEdit: false,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onGestaoChange: noop,
      },
    });
    const selects = container.querySelectorAll("select");
    selects.forEach((s) => expect(s.disabled).toBe(true));
  });

  it("each row has min-height via role-row class", () => {
    const { container } = render(UserRoleControl, {
      props: {
        user: makeUser(),
        viewerRoles: adminViewer,
        canEdit: true,
        onAlmocoChange: noop,
        onAtendimentoChange: noop,
        onGestaoChange: noop,
      },
    });
    expect(container.querySelectorAll(".role-row").length).toBe(3);
  });
});
