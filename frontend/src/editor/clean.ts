import {mathPlugin} from "./plugins/math.js";
import {queryPlugin} from "./plugins/query.js";
import {Extension} from "@codemirror/state";
import {lineWrapperPlugin} from "./lineWrapper.js";
import {linkPlugin} from "./plugins/link.js";
import {emphasisPlugin} from "./plugins/emphasis.js";
import {taskPlugin} from "./plugins/task.js";
import {tablePlugin} from "./plugins/table.js";
import {frontmatterPlugin} from "./plugins/frontmatter.js";

// All live-preview ("clean") editor plugins, in application order.
export function cleanPlugins(): Extension[] {
  return [
    frontmatterPlugin(),
    mathPlugin(),
    lineWrapperPlugin(),
    linkPlugin(),
    emphasisPlugin(),
    taskPlugin(),
    tablePlugin(),
    queryPlugin(),
  ];
}
