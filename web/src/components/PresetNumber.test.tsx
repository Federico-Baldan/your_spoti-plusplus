import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { PresetNumber } from "./PresetNumber";

function show(initial = 90) {
  const changed = vi.fn();
  function Field() {
    const [value, setValue] = useState(initial);
    return (
      <PresetNumber
        value={value}
        presets={[30, 90]}
        onChange={(n) => {
          changed(n);
          setValue(n);
        }}
        label="Tage"
        unit="Tage"
        min={1}
        max={3650}
      />
    );
  }
  render(<Field />);
  return { changed, field: screen.getByRole("spinbutton") };
}

describe("PresetNumber field", () => {
  it("can be emptied and gives the number that was typed", async () => {
    const user = userEvent.setup();
    const { changed, field } = show();
    await user.type(field, "{Backspace}{Backspace}");
    expect(field).toHaveValue(null);
    await user.type(field, "45");
    expect(field).toHaveValue(45);
    await user.tab();
    expect(changed.mock.calls).toEqual([[45]]);
  });

  it("applies a number after a pause, without leaving the field", async () => {
    const user = userEvent.setup();
    const { changed, field } = show();
    await user.clear(field);
    await user.type(field, "120");
    await vi.waitFor(() => expect(changed).toHaveBeenCalledWith(120), {
      timeout: 3000,
    });
    expect(changed).toHaveBeenCalledTimes(1);
  });

  it("keeps the old value when left empty and clamps on leaving", async () => {
    const user = userEvent.setup();
    const { changed, field } = show();
    await user.clear(field);
    await user.tab();
    expect(field).toHaveValue(90);
    expect(changed).not.toHaveBeenCalled();
    await user.clear(field);
    await user.type(field, "99999{Enter}");
    expect(changed.mock.calls).toEqual([[3650]]);
    expect(field).toHaveValue(3650);
  });
});
