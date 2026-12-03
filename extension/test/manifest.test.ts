import assert from "node:assert/strict";
import { createPublicKey } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import { describe, it } from "node:test";

import { iconFile, iconSizes } from "../scripts/build-variant.ts";
import { extensionIdFromManifestKey } from "./helpers/extensionId.ts";
import { extensionDir } from "./helpers/paths.ts";
import {
  minimumChromeDocs,
  minimumChromePhrase,
} from "./helpers/readmeVersions.ts";
import { readRepoFile } from "./helpers/repoFile.ts";

/** The extension ID fixed for this extension and recorded in the design. */
const recordedExtensionId = "clfmbbcdpnjcefbdihdoahomaifbabkk";

const manifest = JSON.parse(
  readFileSync(path.join(extensionDir, "static", "manifest.json"), "utf8"),
) as Record<string, unknown>;

const localesDir = path.join(extensionDir, "static", "_locales");

/** The locale directories under static/_locales, sorted. */
function localeDirs(): string[] {
  return readdirSync(localesDir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort();
}

/** Every entry name directly under dir, sorted, whatever its kind. */
function entryNames(dir: string): string[] {
  return readdirSync(dir).sort();
}

/** Every catalog, by locale directory name. */
function catalogs(): Map<string, Record<string, unknown>> {
  const byLocale = new Map<string, Record<string, unknown>>();
  for (const locale of localeDirs()) {
    const file = path.join(localesDir, locale, "messages.json");
    byLocale.set(
      locale,
      JSON.parse(readFileSync(file, "utf8")) as Record<string, unknown>,
    );
  }
  return byLocale;
}

/** Every __MSG_<name>__ name in the manifest's strings, lower-cased. */
function manifestMessageNames(): Set<string> {
  const names = new Set<string>();
  const visit = (value: unknown): void => {
    if (typeof value === "string") {
      for (const [text] of value.matchAll(/__MSG_(.+?)__/g)) {
        names.add(
          text.slice("__MSG_".length, text.length - "__".length).toLowerCase(),
        );
      }
    } else if (typeof value === "object" && value !== null) {
      for (const child of Object.values(value)) {
        visit(child);
      }
    }
  };
  visit(manifest);
  return names;
}

/** Chrome accepts only ASCII letters and digits, `_` and `@`, and reserves @@. */
function assertValidMessageName(name: string): void {
  assert.match(name, /^[A-Za-z0-9_@]+$/, name);
  assert.ok(!name.startsWith("@@"), name);
}

/** True when text contains Japanese script: hiragana, katakana or kanji. */
function hasJapaneseScript(text: string): boolean {
  return /[\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Han}]/u.test(text);
}

/** The message string of one catalog entry. */
function messageOf(
  catalog: Record<string, unknown>,
  name: string,
  locale: string,
): string {
  const label = `${locale}/${name}`;
  const entry = catalog[name];
  assert.ok(typeof entry === "object" && entry !== null, label);
  const message = (entry as Record<string, unknown>)["message"];
  assert.ok(typeof message === "string", label);
  return message;
}

describe("permissions", () => {
  it("declares exactly the three permissions the design requires", () => {
    // storage holds the API key (local) and the job records (session). No
    // host_permissions: the API is reached without one, and no tabs, history,
    // downloads or clipboard permission.
    assert.deepEqual(manifest["permissions"], [
      "activeTab",
      "scripting",
      "storage",
    ]);
  });
});

describe("undeclared keys", () => {
  it("declares exactly the keys the design lists", () => {
    // No host_permissions, content_scripts, web_accessible_resources or
    // externally_connectable.
    assert.deepEqual(Object.keys(manifest).sort(), [
      "action",
      "background",
      "content_security_policy",
      "default_locale",
      "description",
      "icons",
      "incognito",
      "key",
      "manifest_version",
      "minimum_chrome_version",
      "name",
      "options_ui",
      "permissions",
      "version",
    ]);
  });
});

describe("fixed fields", () => {
  it("uses manifest version 3", () => {
    assert.equal(manifest["manifest_version"], 3);
  });

  it("requires Chrome 142", () => {
    // The minimum is the stable release a year before the design date; every
    // feature used (storage.session, getKeys, wasm-unsafe-eval) is older.
    assert.equal(manifest["minimum_chrome_version"], "142");
  });

  for (const { path: docPath, locale } of minimumChromeDocs) {
    it(`${docPath} states the minimum Chrome version the manifest sets`, () => {
      const stated = [
        ...readRepoFile(docPath).matchAll(minimumChromePhrase[locale]),
      ].map((match) => match[1]);
      assert.notEqual(stated.length, 0, `${docPath} states no version`);
      for (const version of stated) {
        assert.equal(version, manifest["minimum_chrome_version"], docPath);
      }
    });
  }

  it("runs background.js as a module service worker", () => {
    assert.deepEqual(manifest["background"], {
      service_worker: "background.js",
      type: "module",
    });
  });

  it("opens popup.html from the toolbar icon", () => {
    assert.deepEqual(manifest["action"], {
      default_popup: "popup.html",
      default_icon: {
        "16": iconFile(16),
        "32": iconFile(32),
        "48": iconFile(48),
      },
    });
  });

  it("declares an icon file for each size build-variant.ts names", () => {
    assert.deepEqual(
      manifest["icons"],
      Object.fromEntries(
        iconSizes.map((size) => [String(size), iconFile(size)]),
      ),
    );
  });

  it("names and describes the extension through catalog messages", () => {
    assert.equal(manifest["name"], "__MSG_extName__");
    assert.equal(manifest["description"], "__MSG_extDescription__");
  });

  it("opens the options page in a tab", () => {
    assert.deepEqual(manifest["options_ui"], {
      page: "options.html",
      open_in_tab: true,
    });
  });

  it("does not allow the extension in incognito mode", () => {
    assert.equal(manifest["incognito"], "not_allowed");
  });

  it("limits extension pages to the extension and the Anthropic API origin", () => {
    assert.deepEqual(manifest["content_security_policy"], {
      extension_pages:
        "script-src 'self' 'wasm-unsafe-eval'; object-src 'self'; connect-src 'self' https://api.anthropic.com; img-src 'self'; media-src 'none'; frame-src 'none'; form-action 'none'",
    });
  });

  it("gives the extension a version", () => {
    assert.equal(manifest["version"], "0.1.0");
  });
});

describe("locales", () => {
  it("makes en the default locale", () => {
    assert.equal(manifest["default_locale"], "en");
  });

  it("holds exactly the en and ja catalogs, each with only messages.json", () => {
    // The design requires exactly these two locale directories, each holding
    // only its messages.json.
    const locales = localeDirs();
    assert.deepEqual(locales, ["en", "ja"]);
    for (const locale of locales) {
      assert.deepEqual(entryNames(path.join(localesDir, locale)), [
        "messages.json",
      ]);
    }
  });

  it("gives every catalog entry a message string and no unexpected fields, without placeholders", () => {
    const byLocale = catalogs();
    // Precondition: the walk reached the catalogs.
    assert.ok(byLocale.size > 0, "found no catalogs");
    for (const [locale, catalog] of byLocale) {
      assert.notEqual(Object.keys(catalog).length, 0, locale);
      for (const [name, entry] of Object.entries(catalog)) {
        const label = `${locale}/${name}`;
        assertValidMessageName(name);
        assert.ok(typeof entry === "object" && entry !== null, label);
        const fields = entry as Record<string, unknown>;
        assert.deepEqual(
          Object.keys(fields).filter(
            (key) => key !== "message" && key !== "description",
          ),
          [],
          label,
        );
        const message = fields["message"];
        assert.ok(typeof message === "string", label);
        // A $ starts a Chrome placeholder; the catalogs use plain strings.
        assert.ok(!message.includes("$"), label);
        if ("description" in fields) {
          assert.ok(typeof fields["description"] === "string", label);
        }
      }
    }
  });

  it("resolves every manifest placeholder in both catalogs under Chrome's name rule", () => {
    const names = manifestMessageNames();
    // Precondition: the scan reached the manifest's catalog references.
    assert.ok(names.size > 0, "the manifest refers to catalog messages");
    for (const name of names) {
      assertValidMessageName(name);
    }
    const byLocale = catalogs();
    assert.ok(byLocale.size > 0, "found no catalogs");
    for (const [locale, catalog] of byLocale) {
      const keys = Object.keys(catalog).map((key) => key.toLowerCase());
      for (const name of names) {
        assert.ok(keys.includes(name), `${locale}: ${name}`);
      }
    }
  });

  it("gives each locale the decided release name, development name and description", () => {
    const byLocale = catalogs();
    // The extension is named and described by the values decided per locale;
    // a changed name, note or description fails here.
    const decided = [
      {
        locale: "en",
        extName: "YomuDoga for YouTube™",
        extNameDev: "YomuDoga (development build)",
        extDescription:
          "Turns YouTube™ videos into readable Japanese magazine-style column articles from your selected transcript with AI.",
      },
      {
        locale: "ja",
        extName: "ヨムドウガ for YouTube™",
        extNameDev: "ヨムドウガ（開発用のビルド）",
        extDescription:
          "YouTube™ 動画を、さっと読める新聞・雑誌風の日本語コラム記事に。選んだ文字起こしから、AI が読みやすく編集します。",
      },
    ];
    // Precondition: the walk reached exactly the decided locales.
    assert.equal(byLocale.size, decided.length);
    for (const { locale, extName, extNameDev, extDescription } of decided) {
      const catalog = byLocale.get(locale);
      assert.ok(catalog !== undefined, locale);
      assert.equal(messageOf(catalog, "extName", locale), extName, locale);
      assert.equal(
        messageOf(catalog, "extNameDev", locale),
        extNameDev,
        locale,
      );
      const description = messageOf(catalog, "extDescription", locale);
      assert.equal(description, extDescription, locale);
      // Chrome rejects a manifest description longer than 132 characters.
      assert.ok(description.length <= 132, locale);
      // The description is written in its own language: Japanese has
      // Japanese script, English has none.
      assert.equal(hasJapaneseScript(description), locale === "ja", locale);
    }
  });
});

describe("key", () => {
  const key = manifest["key"];

  it("is an RSA 2048-bit SubjectPublicKeyInfo", () => {
    assert.ok(typeof key === "string");
    const publicKey = createPublicKey({
      key: Buffer.from(key, "base64"),
      format: "der",
      type: "spki",
    });
    assert.equal(publicKey.asymmetricKeyType, "rsa");
    assert.equal(publicKey.asymmetricKeyDetails?.modulusLength, 2048);
  });

  it("derives the recorded extension ID", () => {
    assert.ok(typeof key === "string");
    assert.equal(extensionIdFromManifestKey(key), recordedExtensionId);
  });

  it("rejects a value that is not a public key", () => {
    assert.throws(() => extensionIdFromManifestKey("AAAA"));
  });
});
