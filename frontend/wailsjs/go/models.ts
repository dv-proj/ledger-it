export namespace main {
	
	export class ShellState {
	    language: string;
	    languages: string[];
	    db_path: string;
	    db_title: string;
	    wal: boolean;
	    startup_error: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new ShellState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.languages = source["languages"];
	        this.db_path = source["db_path"];
	        this.db_title = source["db_title"];
	        this.wal = source["wal"];
	        this.startup_error = source["startup_error"];
	        this.version = source["version"];
	    }
	}

}

