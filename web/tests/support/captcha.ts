import { onTestFinished } from "vitest";

/** Stands in for the widget of the provider until the end of the test. Its button gives "the token". */
export function fakeCaptcha(): void {
  window.turnstile = {
    render: (container, { callback }) => {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = "I am human";
      button.addEventListener("click", () => callback("the token"));
      container.replaceChildren(button);
      return "widget";
    },
    remove: () => undefined,
  };
  onTestFinished(() => {
    delete window.turnstile;
  });
}
