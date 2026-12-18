// Modal explaining how to update Yily for the detected deployment. Users can
// switch between Docker Compose, docker run and binary setups.
import { createEffect, createMemo, createSignal, For, onCleanup, Show } from "solid-js";
import { copyToClipboard } from "../../lib/clipboard";
import { t } from "../../lib/i18n";
import { deploymentKind, formatVersion } from "../../lib/version";
import { closeUpdateDialog, serverVersion, updateDialogOpen, updateInfo } from "../../store";
import { Button, ChipButton, Icon } from "../ui";
import { Dialog } from "./Dialog";

type UpdateMethod = "compose" | "docker" | "binary";

const METHODS: UpdateMethod[] = ["compose", "docker", "binary"];

const METHOD_LABEL: Record<UpdateMethod, string> = {
  compose: "update.dockerCompose",
  docker: "update.dockerRun",
  binary: "update.method.binary",
};

const UPDATE_GUIDE_URL =
  "https://github.com/yannick2009/yily/blob/main/docs/operations.md#5-upgrade";

interface CommandSection {
  label?: string;
  hint?: string;
  code: string;
}

// releaseDownloadSteps returns the shared download-and-verify steps for the
// server binary. ${VERSION} stays literal: it is a shell variable.
function releaseDownloadSteps(version: string): string[] {
  return [
    `VERSION=${version}`,
    'curl -fsSLO "https://github.com/yannick2009/yily/releases/download/v${VERSION}/yily_${VERSION}_linux_amd64.tar.gz"',
    'curl -fsSLO "https://github.com/yannick2009/yily/releases/download/v${VERSION}/checksums.txt"',
    "sha256sum -c checksums.txt --ignore-missing",
    'tar -xzf "yily_${VERSION}_linux_amd64.tar.gz"',
    'chmod -R u+w "yily_${VERSION}_linux_amd64/dist"',
  ];
}

// methodForDeployment picks the default tab from the detected deployment.
// Docker hosts default to Compose; the user can still switch to docker run.
function methodForDeployment(deployment: string | undefined): UpdateMethod {
  return deploymentKind(deployment) === "docker" ? "compose" : "binary";
}

// CommandSections renders a list of labelled shell snippets.
function CommandSections(props: { sections: CommandSection[] }) {
  return (
    <For each={props.sections}>
      {(section) => (
        <div class="space-y-1.5">
          <Show when={section.label}>
            <p class="text-xs font-medium uppercase tracking-wide text-ink-faint">
              {section.label}
            </p>
          </Show>
          <Show when={section.hint}>
            <p class="text-xs text-ink-muted">{section.hint}</p>
          </Show>
          <CommandBlock code={section.code} />
        </div>
      )}
    </For>
  );
}

// CommandBlock renders a shell snippet with a copy button.
function CommandBlock(props: { code: string }) {
  const [copied, setCopied] = createSignal(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));

  const copy = async () => {
    if (!(await copyToClipboard(props.code))) return;
    setCopied(true);
    clearTimeout(timer);
    timer = setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div class="relative overflow-hidden rounded-lg border border-line bg-surface-2">
      <button
        type="button"
        onClick={() => void copy()}
        class="absolute right-2 top-2 inline-flex items-center gap-1 rounded-md border border-line bg-surface px-2 py-1 text-xs font-medium text-ink-muted transition-colors hover:text-ink"
        aria-label={t("common.copy")}
      >
        <Icon name={copied() ? "check" : "copy"} size={13} />
        {copied() ? t("common.copied") : t("common.copy")}
      </button>
      <pre class="overflow-x-auto p-3 pr-24 font-mono text-xs leading-5 text-ink">
        <code>{props.code}</code>
      </pre>
    </div>
  );
}

export function UpdateDialog() {
  const [method, setMethod] = createSignal<UpdateMethod>("binary");

  const detectedDeployment = createMemo(() => deploymentKind(serverVersion()?.deployment));
  const updateAvailable = () => updateInfo()?.update_available === true;

  // Reset the selected tab to the detected setup each time the dialog opens.
  createEffect(() => {
    if (!updateDialogOpen()) return;
    setMethod(methodForDeployment(serverVersion()?.deployment));
  });

  const currentVersion = () => formatVersion(serverVersion()?.version ?? "") || "…";
  const latestVersion = () => {
    const latest = updateInfo()?.latest_version?.trim() ?? "";
    return latest ? formatVersion(latest) : "";
  };
  // Version injected into commands: the latest release when known, otherwise
  // a neutral placeholder so the snippets stay copy-pasteable.
  const commandVersion = () => updateInfo()?.latest_version?.trim() || "X.Y.Z";

  const sections = createMemo<CommandSection[]>(() => {
    const version = commandVersion();
    switch (method()) {
      case "compose":
        return [
          {
            label: t("update.composeImageHint"),
            code: `image: ghcr.io/yannick2009/yily:${version}`,
          },
          {
            code: ["docker compose pull yily", "docker compose up -d yily"].join("\n"),
          },
        ];
      case "docker":
        return [
          {
            code: [
              `docker pull ghcr.io/yannick2009/yily:${version}`,
              "docker stop yily && docker rm yily",
              "docker run -d --name yily --restart unless-stopped -p 52015:52015 \\",
              "  -v yily-data:/data --env-file yily.env \\",
              `  ghcr.io/yannick2009/yily:${version}`,
            ].join("\n"),
          },
        ];
      case "binary":
        return [
          {
            code: [
              ...releaseDownloadSteps(version),
              "# stop the running server",
              'cp "yily_${VERSION}_linux_amd64/yily" .',
              'cp -r "yily_${VERSION}_linux_amd64/dist/" dist/',
              "# load yily.env and start the server",
              "set -a; . ./yily.env; set +a",
              "./yily",
            ].join("\n"),
          },
        ];
    }
  });

  const releaseUrl = () => updateInfo()?.release_url ?? "";

  return (
    <Dialog
      open={updateDialogOpen()}
      onClose={closeUpdateDialog}
      title={t("update.title")}
      size="lg"
      footer={
        <>
          <Show when={releaseUrl()}>
            <a
              href={releaseUrl()}
              target="_blank"
              rel="noreferrer"
              class="inline-flex h-9 items-center justify-center gap-1.5 rounded-lg border border-line bg-surface px-3.5 text-sm font-medium text-ink hover:bg-surface-2"
            >
              <Icon name="github" size={15} />
              {t("update.releaseNotes")}
            </a>
          </Show>
          <Button variant="secondary" icon="x" onClick={closeUpdateDialog}>
            {t("common.close")}
          </Button>
        </>
      }
    >
      <div class="space-y-4">
        <div class="rounded-lg border border-line bg-surface-2 p-3 text-sm text-ink-muted">
          <Show
            when={updateAvailable()}
            fallback={<p>{t("update.currentSummary", { current: currentVersion() })}</p>}
          >
            <p class="font-medium text-ink">
              {t("update.availableSummary", {
                current: currentVersion(),
                latest: latestVersion(),
              })}
            </p>
          </Show>
          <p class="mt-1 flex items-center gap-1.5 text-xs text-ink-faint">
            <Icon name="info" size={13} />
            {t("update.detected", { method: t(`update.method.${detectedDeployment()}`) })}
          </p>
        </div>

        <div>
          <div class="flex flex-wrap gap-2">
            <For each={METHODS}>
              {(m) => (
                <ChipButton size="sm" active={method() === m} onClick={() => setMethod(m)}>
                  {t(METHOD_LABEL[m])}
                </ChipButton>
              )}
            </For>
          </div>
          <p class="mt-3 text-sm text-ink-muted">{t(`update.steps.${method()}`)}</p>
        </div>

        <CommandSections sections={sections()} />

        <div class="flex gap-2.5 rounded-lg border border-warning/30 bg-warning-subtle p-3 text-xs text-ink-muted">
          <Icon name="info" size={15} class="mt-0.5 shrink-0 text-warning" />
          <p>
            {t("update.backupHint")}{" "}
            <a
              href={UPDATE_GUIDE_URL}
              target="_blank"
              rel="noreferrer"
              class="font-medium text-brand hover:underline"
            >
              {t("update.upgradeGuide")}
            </a>
          </p>
        </div>
      </div>
    </Dialog>
  );
}
