import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { CollectedInput } from "../src/core/collect.ts";
import { acceptMetadata } from "../src/core/metadata.ts";
import { buildCollectedView } from "../src/core/popupView.ts";
import { prepareSend } from "../src/core/prepare.ts";
import { renderPopup } from "../src/ui/render.ts";
import { popupDocument, popupElements, viewerDocument } from "./helpers/dom.ts";

/** Every element a user can press or focus, in document order. */
const interactiveSelector =
  "a[href], button, input, select, textarea, summary, [tabindex], [contenteditable]";

/** The stylesheets a page loads, in document order. */
function stylesheets(doc: Document): (string | null)[] {
  return Array.from(doc.querySelectorAll("link[rel=stylesheet]"), (link) =>
    link.getAttribute("href"),
  );
}

/** An element's tag name and id, such as "section#video". */
function describeElement(element: Element): string {
  return `${element.tagName.toLowerCase()}#${element.id}`;
}

describe("popup.html skeleton", () => {
  it("holds the build mark, the five containers and the options button in display order, each hidden", () => {
    const doc = popupDocument();
    const containers = Array.from(doc.body.children).filter(
      (child) => child.tagName.toLowerCase() !== "script",
    );
    assert.deepEqual(containers.map(describeElement), [
      "p#build-mark",
      "section#video",
      "section#checks",
      "section#rejection",
      "section#action",
      "details#details",
      "button#options",
    ]);
    for (const element of containers) {
      assert.equal(element.hasAttribute("hidden"), true, element.id);
    }
  });

  it("loads the shared theme before the popup's layout", () => {
    assert.deepEqual(stylesheets(popupDocument()), ["theme.css", "style.css"]);
  });

  it("starts in English until startPopup sets the display language", () => {
    assert.equal(popupDocument().documentElement.lang, "en");
  });

  it("has the static page title YomuDoga", () => {
    assert.equal(popupDocument().title, "YomuDoga");
  });

  it("names the rejection card by the reason's sentence", () => {
    const doc = popupDocument();
    assert.equal(
      doc.getElementById("rejection")?.getAttribute("aria-labelledby"),
      "rejection-text",
    );
  });

  it("puts a hidden setup button, a disabled primary button, a hidden secondary button and then the status region in the action section", () => {
    const action = popupDocument().getElementById("action");
    assert.ok(action !== null);
    assert.deepEqual(Array.from(action.children, describeElement), [
      "button#setup",
      "button#primary",
      "button#secondary",
      "div#status",
    ]);
    const [setup, primary, secondary, status] = Array.from(action.children);
    assert.equal(setup?.getAttribute("type"), "button");
    assert.equal(setup?.hasAttribute("hidden"), true);
    assert.equal(primary?.getAttribute("type"), "button");
    assert.equal(primary?.hasAttribute("disabled"), true);
    assert.equal(secondary?.getAttribute("type"), "button");
    assert.equal(secondary?.hasAttribute("hidden"), true);
    assert.equal(status?.getAttribute("role"), "status");
    // The summary repeats what the checks section draws, so it is read out
    // but not shown a second time.
    assert.equal(status?.classList.contains("visually-hidden"), true);
  });

  it("has the status region as its only live region", () => {
    const doc = popupDocument();
    assert.deepEqual(
      Array.from(
        doc.querySelectorAll("[role=status], [role=alert], [aria-live]"),
        describeElement,
      ),
      ["div#status"],
    );
  });

  it("leaves only the four buttons and the details toggle to press, in display order, without tabindex", () => {
    // The toggle is drawn by renderPopup, so the shipped skeleton is checked
    // once a collected view is drawn into it.
    const elements = popupElements();
    const input = {
      selection: "selection",
      url: "https://www.youtube.com/watch?v=abc",
      title: "A tab title",
    } as CollectedInput;
    const metadata = acceptMetadata({ descriptionCollapsed: false });
    renderPopup(
      elements,
      buildCollectedView(input, metadata, prepareSend(input, metadata.values)),
      "en",
    );
    const doc = elements.primary.ownerDocument;
    const interactive = Array.from(doc.querySelectorAll(interactiveSelector));
    assert.deepEqual(
      interactive.map((element) => element.tagName.toLowerCase()),
      ["button", "button", "button", "summary", "button"],
    );
    assert.equal(interactive[0], elements.setup);
    assert.equal(interactive[1], elements.primary);
    assert.equal(interactive[2], elements.secondary);
    assert.equal(interactive[3]?.parentElement, elements.details);
    assert.equal(interactive[4], elements.options);
    assert.equal(doc.querySelector("[tabindex]"), null);
  });
});

describe("viewer.html skeleton", () => {
  it("loads the shared theme before the viewer's layout", () => {
    assert.deepEqual(stylesheets(viewerDocument()), [
      "theme.css",
      "viewer.css",
    ]);
  });

  it("starts in English until the viewer sets the display language", () => {
    assert.equal(viewerDocument().documentElement.lang, "en");
  });

  it("has the static page title YomuDoga before the viewer sets it", () => {
    assert.equal(viewerDocument().title, "YomuDoga");
  });

  it("orders the heading, channel name, video link, existing-article notice, state, length warning, article and operations as they are shown", () => {
    const doc = viewerDocument();
    assert.deepEqual(
      Array.from(doc.querySelectorAll("[id]"), describeElement),
      [
        "header#video",
        "h1#heading",
        "p#channel",
        "a#video-link",
        "section#existing",
        "section#state",
        "div#state-status",
        "section#length-warning",
        "section#article",
        "section#actions",
        "button#save",
        "button#copy",
        "div#action-status",
      ],
    );
  });

  it("has two status regions, the state summary outside the state section and the operation result among the operations", () => {
    const doc = viewerDocument();
    assert.deepEqual(
      Array.from(
        doc.querySelectorAll("[role=status], [role=alert], [aria-live]"),
        describeElement,
      ),
      ["div#state-status", "div#action-status"],
    );
    for (const region of doc.querySelectorAll("[role=status]")) {
      assert.equal(region.closest("#state"), null, region.id);
    }
    assert.equal(
      doc.getElementById("action-status")?.parentElement?.id,
      "actions",
    );
  });

  it("starts with native buttons disabled and the link opening a new tab without the opener or referrer", () => {
    const doc = viewerDocument();
    for (const id of ["save", "copy"]) {
      const button = doc.getElementById(id);
      assert.equal(button?.tagName.toLowerCase(), "button", id);
      assert.equal(button?.getAttribute("type"), "button", id);
      assert.equal(button?.hasAttribute("disabled"), true, id);
    }
    const link = doc.getElementById("video-link");
    assert.equal(link?.getAttribute("target"), "_blank");
    assert.equal(link?.getAttribute("rel"), "noopener noreferrer");
    assert.equal(link?.hasAttribute("href"), false);
    assert.equal(doc.querySelector("[tabindex]"), null);
  });
});
