export namespace main {
	
	export class ShellState {
	    language: string;
	    languages: string[];
	    db_path: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new ShellState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.languages = source["languages"];
	        this.db_path = source["db_path"];
	        this.version = source["version"];
	    }
	}

}

