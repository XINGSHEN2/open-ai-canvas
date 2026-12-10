import { expect, test } from "bun:test";
import type { GenerationTask } from "../src/services/api/task-center";
import { creationMediaDisplayMessage, deliveredVideoKeys, materializeCreationTaskResults, reconcileCreationTaskMessages } from "../src/pages/create/creation-conversations";
import type { CreationMessage } from "../src/pages/create/creation-types";

const task = { id: "t4", type: "canvas_video", status: "succeeded", clientContext: { conversationId: "c", messageId: "m" }, updatedAt: "2026-11-27T01:00:00Z", outputs: [{ providerArtifactRef: "resource:mp4" }] } as GenerationTask;
const card = { id: "m", role: "assistant", mode: "video", status: "pending", content: "", taskIds: ["t4"], createdAt: task.updatedAt } as CreationMessage;

test("a delivered video replaces the placeholder before asset indexing completes", () => {
    for (const status of ["queued", "running", "failed", "cancelled"] as const) {
        expect(deliveredVideoKeys({ ...task, status })).toEqual([]);
    }
    expect(creationMediaDisplayMessage(card)).toBe(card);
    const waiting = { ...card, resultStorageKeys: deliveredVideoKeys(task) };
    expect(creationMediaDisplayMessage(waiting)).toMatchObject({ status: "done", resultStorageKeys: ["resource:mp4"] });
    expect(waiting.status).toBe("pending"); // keep the asset consumer alive
});

test("a local indexing failure cannot erase a succeeded server resource", async () => {
    const runtime = { runGenerationConsumer: async () => { throw new Error("asset index unavailable"); } } as unknown as typeof import("../src/pages/create/creation-runtime");
    const results = await materializeCreationTaskResults(runtime, [task]);
    const conv = [{ id: "c", title: "test", updatedAt: task.updatedAt, messages: [card] }];
    expect(reconcileCreationTaskMessages(runtime, conv, results)[0].messages[0]).toMatchObject({ status: "done", resultStorageKeys: ["resource:mp4"] });
});
