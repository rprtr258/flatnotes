import * as process from "process";

const host = "http://localhost:8080";

switch (process.argv[2]) {
  case "search-all": {
    const result = await fetch(`${host}/api/search?term=*`);
    console.log(await result.json());
    break;
  }
  case "search-term": {
    const result = await fetch(`${host}/api/search?term=play`);
    console.log(await result.json());
    break;
  }
  case "tags": {
    const result = await fetch(`${host}/api/tags`);
    console.log(await result.json());
    break;
  }
  default:
    console.log("unknown command");
    process.exit(1);
}
