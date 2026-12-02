export function formatProgress(value:number):string {return `${Math.round(Math.max(0,Math.min(1,Number.isFinite(value)?value:0))*100)}%`}
export function categoryIDs(value:string):number[] {return [...new Set(value.split(',').map(x=>Number(x.trim())).filter(x=>Number.isInteger(x)&&x>0))]}
