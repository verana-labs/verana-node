/**
 * Journey Results Storage
 * Stores and retrieves journey results for reuse across tests
 * Similar to the Go test harness journey_results system
 */

import * as fs from "fs";
import * as path from "path";

const JOURNEY_RESULTS_DIR = path.join(__dirname, "../../journey_results");

/**
 * Journey result structure matching Go test harness
 */
export interface JourneyResult {
  // Journey 1: Ecosystem and Schema
  ecosystemId?: string;
  schemaId?: string;
  did?: string;

  // DE + EC authz setup
  authorityAddress?: string;
  delegateAddress?: string;

  // MOD-CO Corporation setup
  corporationId?: string;
  policyAddress?: string;
}

/**
 * Ensures the journey_results directory exists
 */
function ensureResultsDir(): void {
  if (!fs.existsSync(JOURNEY_RESULTS_DIR)) {
    fs.mkdirSync(JOURNEY_RESULTS_DIR, { recursive: true });
  }
}

/**
 * Saves a journey result to a JSON file
 * @param journeyName - Name of the journey (e.g., "create-tr", "create-cs")
 * @param result - The result data to save
 */
export function saveJourneyResult(journeyName: string, result: JourneyResult): void {
  ensureResultsDir();
  const filePath = path.join(JOURNEY_RESULTS_DIR, `${journeyName}.json`);
  fs.writeFileSync(filePath, JSON.stringify(result, null, 2), "utf-8");
  console.log(`  💾 Saved journey result to: ${filePath}`);
}

/**
 * Loads a journey result from a JSON file
 * @param journeyName - Name of the journey (e.g., "create-tr", "create-cs")
 * @returns The result data, or null if not found
 */
export function loadJourneyResult(journeyName: string): JourneyResult | null {
  const filePath = path.join(JOURNEY_RESULTS_DIR, `${journeyName}.json`);

  if (!fs.existsSync(filePath)) {
    return null;
  }

  try {
    const content = fs.readFileSync(filePath, "utf-8");
    return JSON.parse(content) as JourneyResult;
  } catch (error) {
    console.error(`  ⚠️  Failed to load journey result from ${filePath}:`, error);
    return null;
  }
}

/**
 * Checks if a journey result exists
 * @param journeyName - Name of the journey
 * @returns true if the result file exists
 */
export function hasJourneyResult(journeyName: string): boolean {
  const filePath = path.join(JOURNEY_RESULTS_DIR, `${journeyName}.json`);
  return fs.existsSync(filePath);
}

/**
 * Gets the active Ecosystem and Schema from journey results
 * This is the standard EC/CS that tests should use
 * @returns The result with ecosystemId and schemaId, or null if not found
 */
export function getActiveECAndSchema(): { ecosystemId: number; schemaId: number; did: string } | null {
  const ecResult = loadJourneyResult("active-ec");
  const csResult = loadJourneyResult("active-cs");

  if (ecResult?.ecosystemId && csResult?.schemaId && (ecResult?.did || csResult?.did)) {
    return {
      ecosystemId: parseInt(ecResult.ecosystemId, 10),
      schemaId: parseInt(csResult.schemaId, 10),
      did: ecResult.did || csResult.did || "",
    };
  }

  return null;
}

/**
 * Saves the active Ecosystem (replaces any existing active EC)
 */
export function saveActiveEC(ecosystemId: number, did: string): void {
  saveJourneyResult("active-ec", {
    ecosystemId: ecosystemId.toString(),
    did: did,
  });
}

/**
 * Saves the active Credential Schema (replaces any existing active CS)
 */
export function saveActiveCS(schemaId: number, ecosystemId: number, did: string): void {
  saveJourneyResult("active-cs", {
    schemaId: schemaId.toString(),
    ecosystemId: ecosystemId.toString(),
    did: did,
  });
}

/**
 * Gets the active Ecosystem
 */
export function getActiveEC(): { ecosystemId: number; did: string } | null {
  const ecResult = loadJourneyResult("active-ec");
  if (ecResult?.ecosystemId && ecResult?.did) {
    return {
      ecosystemId: parseInt(ecResult.ecosystemId, 10),
      did: ecResult.did,
    };
  }
  return null;
}

/**
 * Gets the active Credential Schema
 */
export function getActiveCS(): { schemaId: number; ecosystemId: number; did: string } | null {
  const csResult = loadJourneyResult("active-cs");
  if (csResult?.schemaId && csResult?.ecosystemId && csResult?.did) {
    return {
      schemaId: parseInt(csResult.schemaId, 10),
      ecosystemId: parseInt(csResult.ecosystemId, 10),
      did: csResult.did,
    };
  }
  return null;
}

/**
 * Checks if an Ecosystem is archived by querying the chain
 * This is used to determine if we should reuse saved results or create new ones
 */
export async function isEcosystemArchived(
  client: any,
  ecId: number
): Promise<boolean> {
  try {
    const lcdEndpoint = process.env.VERANA_LCD_ENDPOINT || "http://localhost:1317";
    const response = await fetch(`${lcdEndpoint}/verana/ec/v1/ecosystem/${ecId}`);

    if (!response.ok) {
      // If not found, consider it as "needs creation"
      return true;
    }

    // In v4-rc2 `archived` is a bool (was nullable timestamp).
    const data = (await response.json()) as { ecosystem?: { archived?: boolean | null } };
    return data.ecosystem?.archived === true;
  } catch (error) {
    // On error, assume it might be archived (safer to create new)
    console.log(`  ⚠️  Could not check EC archive status: ${error}`);
    return true;
  }
}

/**
 * Saves the EC authz setup (authority/corporation policy_address + delegate).
 *
 * In v4-rc2 the "authority" is the policy_address of a registered Corporation
 * (see AUTHZ-CHECK-5). We persist it under the legacy `authorityAddress` key
 * for compatibility with existing consumers.
 */
export function saveEcAuthzSetup(authorityAddress: string, delegateAddress: string): void {
  saveJourneyResult("ec-authz-setup", {
    authorityAddress,
    delegateAddress,
  });
}

/**
 * Gets the EC authz setup (corporation policy_address + delegate address).
 */
export function getEcAuthzSetup(): { authorityAddress: string; delegateAddress: string } | null {
  const result = loadJourneyResult("ec-authz-setup");
  if (result?.authorityAddress && result?.delegateAddress) {
    return {
      authorityAddress: result.authorityAddress,
      delegateAddress: result.delegateAddress,
    };
  }
  return null;
}

/**
 * Saves the active Corporation (id + policy_address) created via MOD-CO.
 * Subsequent EC/GF/CS/PERM journeys use `policyAddress` as the signing
 * `corporation` (AUTHZ-CHECK-5).
 */
export function saveActiveCorporation(corporationId: number, policyAddress: string): void {
  saveJourneyResult("active-corporation", {
    corporationId: corporationId.toString(),
    policyAddress,
  });
}

/**
 * Gets the active Corporation (id + policy_address).
 */
export function getActiveCorporation(): { corporationId: number; policyAddress: string } | null {
  const result = loadJourneyResult("active-corporation");
  if (result?.corporationId && result?.policyAddress) {
    return {
      corporationId: parseInt(result.corporationId, 10),
      policyAddress: result.policyAddress,
    };
  }
  return null;
}

/**
 * Saves the CS authz setup (authority + delegate addresses)
 */
export function saveCsAuthzSetup(authorityAddress: string, delegateAddress: string): void {
  saveJourneyResult("cs-authz-setup", {
    authorityAddress,
    delegateAddress,
  });
}

/**
 * Gets the CS authz setup (authority + delegate addresses)
 */
export function getCsAuthzSetup(): { authorityAddress: string; delegateAddress: string } | null {
  const result = loadJourneyResult("cs-authz-setup");
  if (result?.authorityAddress && result?.delegateAddress) {
    return {
      authorityAddress: result.authorityAddress,
      delegateAddress: result.delegateAddress,
    };
  }
  return null;
}

/**
 * Saves the active Ecosystem created for CS journeys
 */
export function saveCsActiveEC(ecosystemId: number): void {
  saveJourneyResult("cs-active-ec", {
    ecosystemId: ecosystemId.toString(),
  });
}

/**
 * Gets the active Ecosystem created for CS journeys
 */
export function getCsActiveEC(): { ecosystemId: number } | null {
  const result = loadJourneyResult("cs-active-ec");
  if (result?.ecosystemId) {
    return {
      ecosystemId: parseInt(result.ecosystemId, 10),
    };
  }
  return null;
}
