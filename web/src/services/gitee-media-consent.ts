export const GITEE_MEDIA_NOTICE = "参考素材将上传至公网临时中转站，供视频模型读取。";

let prompt: (() => Promise<boolean>) | undefined;
export function registerGiteeMediaConsent(handler: () => Promise<boolean>) {
    prompt = handler;
    return () => { if (prompt === handler) prompt = undefined; };
}
export async function requestGiteeMediaConsent() {
    const relay = await prompt?.();
    if (!relay) throw new Error("已取消 Gitee 生成，未上传到公网中转服务");
    return relay;
}
