export namespace db {
	
	export class Video {
	    path: string;
	    watched: boolean;
	    lastPlayedAt: string;
	    lastPositionMs: number;
	    addedAt: string;
	    sizeBytes: number;
	    modifiedAt: string;
	    durationMs: number;
	    width: number;
	    height: number;
	    fps: number;
	    probed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Video(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.watched = source["watched"];
	        this.lastPlayedAt = source["lastPlayedAt"];
	        this.lastPositionMs = source["lastPositionMs"];
	        this.addedAt = source["addedAt"];
	        this.sizeBytes = source["sizeBytes"];
	        this.modifiedAt = source["modifiedAt"];
	        this.durationMs = source["durationMs"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.probed = source["probed"];
	    }
	}

}

export namespace main {
	
	export class ScanScheduleEntry {
	    days: number[];
	    time: string;
	
	    static createFrom(source: any = {}) {
	        return new ScanScheduleEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.days = source["days"];
	        this.time = source["time"];
	    }
	}
	export class ScanSchedule {
	    mode: string;
	    intervalMinutes: number;
	    times: ScanScheduleEntry[];
	
	    static createFrom(source: any = {}) {
	        return new ScanSchedule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.intervalMinutes = source["intervalMinutes"];
	        this.times = this.convertValues(source["times"], ScanScheduleEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ScanState {
	    running: boolean;
	    found: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.found = source["found"];
	    }
	}
	export class StartupState {
	    supported: boolean;
	    enabled: boolean;
	    needsUpdate: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StartupState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.enabled = source["enabled"];
	        this.needsUpdate = source["needsUpdate"];
	    }
	}
	export class Settings {
	    playerPath: string;
	    webPort: number;
	    ffmpegPath: string;
	    ffprobePath: string;
	    includeHidden: boolean;
	    respectNoMedia: boolean;
	    autoScan: boolean;
	    scanSchedule: ScanSchedule;
	    startup: StartupState;
	    dataDir: string;
	    language: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.playerPath = source["playerPath"];
	        this.webPort = source["webPort"];
	        this.ffmpegPath = source["ffmpegPath"];
	        this.ffprobePath = source["ffprobePath"];
	        this.includeHidden = source["includeHidden"];
	        this.respectNoMedia = source["respectNoMedia"];
	        this.autoScan = source["autoScan"];
	        this.scanSchedule = this.convertValues(source["scanSchedule"], ScanSchedule);
	        this.startup = this.convertValues(source["startup"], StartupState);
	        this.dataDir = source["dataDir"];
	        this.language = source["language"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

