export namespace appstate {
	
	export class DialogBounds {
	    x: number;
	    y: number;
	    width: number;
	    height: number;
	    has_bounds: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DialogBounds(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.has_bounds = source["has_bounds"];
	    }
	}
	export class OpenTabs {
	    db_path: string;
	    ids: string[];
	    active: string;
	
	    static createFrom(source: any = {}) {
	        return new OpenTabs(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.db_path = source["db_path"];
	        this.ids = source["ids"];
	        this.active = source["active"];
	    }
	}

}

export namespace main {
	
	export class ShellState {
	    language: string;
	    languages: string[];
	    theme: string;
	    db_path: string;
	    db_title: string;
	    wal: boolean;
	    startup_error: string;
	    version: string;
	    recent_dbs: string[];
	
	    static createFrom(source: any = {}) {
	        return new ShellState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.languages = source["languages"];
	        this.theme = source["theme"];
	        this.db_path = source["db_path"];
	        this.db_title = source["db_title"];
	        this.wal = source["wal"];
	        this.startup_error = source["startup_error"];
	        this.version = source["version"];
	        this.recent_dbs = source["recent_dbs"];
	    }
	}

}

