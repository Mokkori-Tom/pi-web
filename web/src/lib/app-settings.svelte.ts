import { api } from "./api";
import type { AutoStopLimits } from "./autostop";

class AppSettingsStore {
  collapseThinking = $state(true);
  // server has a speech-to-text relay configured: show the composer mic
  transcribe = $state(false);
  dictationLimits = $state<AutoStopLimits>({ silenceMs: 0, maxMs: 0 });

  async load(): Promise<void> {
    try {
      const settings = await api.settings();
      this.collapseThinking = settings.collapseThinking;
      this.transcribe = !!settings.transcribe;
      this.dictationLimits = {
        silenceMs: (settings.transcribeSilence ?? 0) * 1000,
        maxMs: (settings.transcribeMax ?? 0) * 1000,
      };
    } catch {
      // Keep the safe default when settings cannot be loaded.
    }
  }

  async setCollapseThinking(collapseThinking: boolean): Promise<void> {
    const settings = await api.setSettings({ collapseThinking });
    this.collapseThinking = settings.collapseThinking;
  }
}

export const appSettings = new AppSettingsStore();
