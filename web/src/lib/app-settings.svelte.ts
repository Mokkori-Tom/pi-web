import { api } from "./api";

class AppSettingsStore {
  collapseThinking = $state(true);
  // server has a speech-to-text relay configured: show the composer mic
  transcribe = $state(false);

  async load(): Promise<void> {
    try {
      const settings = await api.settings();
      this.collapseThinking = settings.collapseThinking;
      this.transcribe = !!settings.transcribe;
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
