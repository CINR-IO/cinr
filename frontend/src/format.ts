export function formatProgress(value:number):string {return `${Math.round(Math.max(0,Math.min(1,Number.isFinite(value)?value:0))*100)}%`}
export function categoryIDs(value:string):number[] {return [...new Set(value.split(',').map(x=>Number(x.trim())).filter(x=>Number.isInteger(x)&&x>0))]}

export function formatSize(bytes: number): string {
  if (!bytes) return '';
  if (bytes >= 1024 ** 4) return (bytes / 1024 ** 4).toFixed(2) + ' TB';
  if (bytes >= 1024 ** 3) return (bytes / 1024 ** 3).toFixed(1) + ' GB';
  return Math.max(1, Math.round(bytes / 1024 ** 2)) + ' MB';
}

/** A calendar date such as 2026-12-13, in the viewer's own style. */
export const formatDay = (date: string) =>
  date ? new Date(date + 'T12:00:00').toLocaleDateString(undefined, {day: 'numeric', month: 'short', year: 'numeric'}) : 'No air date';

export const episodeCode = (season: number, episode: number) =>
  `S${String(season).padStart(2, '0')}E${String(episode).padStart(2, '0')}`;

export const fileName = (path: string) => path.slice(path.lastIndexOf('/') + 1);
export const folderName = (path: string) => path.slice(0, path.lastIndexOf('/'));
