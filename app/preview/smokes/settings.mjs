// Settings' smokes, one file per part of Settings (settings-*.mjs). Each is { name, screen, mock?, phone?, run }:
// shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { settingsGeneralSmokes } from './settings-general.mjs';
import { settingsMachineSmokes } from './settings-machine.mjs';
import { settingsPeopleSmokes } from './settings-people.mjs';

export const settingsSmokes = [
  ...settingsGeneralSmokes,
  ...settingsMachineSmokes,
  ...settingsPeopleSmokes,
];
