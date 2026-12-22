import type { Platform } from "@/api";
import { describe, expect, it } from "vitest";
import {
  accountAlias,
  marginModeLabel,
  positionAccountModeToken,
  structureLabel,
} from "./usePlatforms";

const platforms: Pick<Platform, "id" | "name" | "adapterAvailable" | "accountStructures">[] = [
  {
    id: "okx",
    name: "OKX",
    adapterAvailable: true,
    accountStructures: [
      {
        id: "okx_unified",
        name: "Unified account",
        accountTypes: [{ id: "trading", name: "Trading" }],
        marginModes: [
          { id: "okx_futures", name: "Futures mode" },
          { id: "okx_pm", name: "Portfolio margin" },
          { id: "okx_future_mode", name: "Future OKX mode" },
        ],
      },
      {
        id: "okx_future_structure",
        name: "Future OKX structure",
        accountTypes: [],
        marginModes: [{ id: "okx_future_mode", name: "Future OKX mode" }],
      },
    ],
  },
  {
    id: "binance",
    name: "Binance",
    adapterAvailable: true,
    accountStructures: [
      {
        id: "binance_classic",
        name: "Classic trading",
        accountTypes: [{ id: "spot", name: "Spot" }],
        marginModes: [],
      },
    ],
  },
];

describe("Identity structure labels", () => {
  it.each([
    ["binance", "binance_classic", "Classic"],
    ["binance", "binance_pm", "Unified"],
    ["okx", "okx_unified", "Unified"],
    ["bybit", "bybit_uta_2_0", "Unified"],
    ["kraken", "kraken_separate", "Classic"],
    ["kraken", "kraken_unified", "Unified"],
  ])("displays %s / %s as %s before and after the catalog loads", (platform, structure, label) => {
    expect(structureLabel(undefined, platform, structure)).toBe(label);
    expect(structureLabel(platforms, platform, structure)).toBe(label);
  });

  it("retains catalog names or raw identifiers for unrecognized structures", () => {
    expect(structureLabel(platforms, "okx", "okx_future_structure")).toBe("Future OKX structure");
    expect(structureLabel(undefined, "okx", "okx_future_structure")).toBe("okx_future_structure");
    expect(structureLabel(platforms, "binance", "okx_unified")).toBe("okx_unified");
  });

  it.each([
    ["okx", "okx_unified", "okx_spot", "Spot"],
    ["okx", "okx_unified", "okx_futures", "Futures"],
    ["okx", "okx_unified", "okx_mcm", "MCM"],
    ["okx", "okx_unified", "okx_pm", "PM"],
    ["bybit", "bybit_uta_2_0", "bybit_isolated", "ISO"],
    ["bybit", "bybit_uta_2_0", "bybit_cross", "MCM"],
    ["bybit", "bybit_uta_2_0", "bybit_pm", "PM"],
  ])(
    "displays %s / %s / %s as %s without needing the catalog",
    (platform, structure, mode, label) => {
      expect(marginModeLabel(undefined, platform, structure, mode)).toBe(label);
      expect(marginModeLabel(platforms, platform, structure, mode)).toBe(label);
    },
  );

  it.each([
    ["okx", "okx_unified"],
    ["bybit", "bybit_uta_2_0"],
  ])("shows Unknown for an unobserved %s mode", (platform, structure) => {
    for (const mode of [null, undefined, ""]) {
      expect(marginModeLabel(undefined, platform, structure, mode)).toBe("Unknown");
      expect(marginModeLabel(platforms, platform, structure, mode)).toBe("Unknown");
    }
  });

  it.each([
    ["binance", "binance_classic"],
    ["binance", "binance_pm"],
    ["kraken", "kraken_separate"],
    ["kraken", "kraken_unified"],
  ])("omits the margin mode for %s / %s", (platform, structure) => {
    expect(marginModeLabel(undefined, platform, structure, null)).toBeNull();
    expect(marginModeLabel(platforms, platform, structure, null)).toBeNull();
  });

  it("retains catalog names or raw identifiers for unrecognized modes", () => {
    expect(marginModeLabel(platforms, "okx", "okx_unified", "okx_future_mode")).toBe(
      "Future OKX mode",
    );
    expect(marginModeLabel(undefined, "okx", "okx_unified", "okx_future_mode")).toBe(
      "okx_future_mode",
    );
    expect(marginModeLabel(platforms, "okx", "okx_unified", "bybit_cross")).toBe("bybit_cross");
    expect(marginModeLabel(platforms, "okx", "okx_future_structure", "okx_future_mode")).toBe(
      "Future OKX mode",
    );
    expect(marginModeLabel(platforms, "okx", "okx_future_structure", null)).toBe("Unknown");
    expect(marginModeLabel(undefined, "future_platform", "future_structure", null)).toBeNull();
  });

  it.each([
    ["binance_classic", null, "Classic"],
    ["binance_pm", null, "PM"],
    ["okx_unified", "okx_spot", "Spot"],
    ["okx_unified", "okx_futures", "Futures"],
    ["okx_unified", "okx_mcm", "MCM"],
    ["okx_unified", "okx_pm", "PM"],
    ["bybit_uta_2_0", "bybit_isolated", "ISO"],
    ["bybit_uta_2_0", "bybit_cross", "MCM"],
    ["bybit_uta_2_0", "bybit_pm", "PM"],
    ["kraken_separate", null, "Classic"],
    ["kraken_unified", null, "Unified"],
  ])("maps the position account %s / %s to %s", (structure, mode, label) => {
    expect(positionAccountModeToken(structure, mode)).toBe(label);
  });

  it("omits an unknown position account token", () => {
    expect(positionAccountModeToken("unknown_structure", null)).toBeNull();
    expect(positionAccountModeToken("okx_unified", "unknown_mode")).toBeNull();
    expect(positionAccountModeToken("unknown_structure", "constructor")).toBeNull();
  });

  it.each(["constructor", "toString", "__proto__"])(
    "treats %s as an unrecognized identifier",
    (identifier) => {
      expect(structureLabel(undefined, "okx", identifier)).toBe(identifier);
      expect(structureLabel(undefined, identifier, "okx_unified")).toBe("okx_unified");
      expect(marginModeLabel(undefined, "okx", "okx_unified", identifier)).toBe(identifier);
      expect(marginModeLabel(undefined, "okx", identifier, "okx_pm")).toBe("okx_pm");
    },
  );

  it.each([
    ["Portfolio margin", "Unified"],
    ["Classic trading", "Classic"],
    ["Unified account", "Unified"],
    ["Unified Trading Account 2.0", "Unified"],
    ["Separate wallets", "Classic"],
    ["Unified wallet", "Unified"],
    ["USDⓈ-M futures", "USDⓈ-M"],
    ["COIN-M futures", "COIN-M"],
    ["Dual investment", "Dual"],
    ["Trading", "Trading"],
    ["Earn", "Earn"],
  ])("maps account name %s to compact alias %s", (name, expected) => {
    expect(accountAlias(name)).toBe(expected);
  });
});
