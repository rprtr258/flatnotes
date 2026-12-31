import js from "@eslint/js";
import {defineConfig} from "eslint/config";
import globals from "globals";
import tseslint from "typescript-eslint";
import stylistic from "@stylistic/eslint-plugin";
import importPlugin from "eslint-plugin-import";
import jest from "eslint-plugin-jest";
import personal, {mdParser} from "@rprtr258/eslint-rules";
import md from "@rprtr258/eslint-rules/markdown";

import vue from "eslint-plugin-vue";
import vueParser from "vue-eslint-parser";

export default defineConfig([
  {files: ["**/*.mjs"], extends: [js.configs.recommended], languageOptions: {globals: globals.node}},
  {
    files: ["**/*.{ts,vue}"],
    extends: [js.configs.recommended, ...tseslint.configs.recommendedTypeChecked],
    languageOptions: {
      globals: globals.browser,
      parserOptions: {
        project: "./tsconfig.json",
        tsconfigRootDir: import.meta.dirname,
        extraFileExtensions: [".vue"],
      },
    },
    plugins: {
      "@rprtr258": personal,
      "@stylistic": stylistic,
      import: importPlugin,
    },
    rules: {
      "eqeqeq": ["error", "always"],
      "object-curly-spacing": ["error", "never"],
      "semi": ["error", "always"],
      "comma-dangle": ["error", "always-multiline"],
      "quotes": ["error", "double", {
        allowTemplateLiterals: true,
        avoidEscape: false,
      }],
      "no-restricted-syntax": ["error", {
        selector: "CallExpression[callee.property.name='forEach']",
        message: "forEach is prohibited. Use for..of or functional methods with value return.",
      }, {
        selector: "AssignmentExpression:not(ExpressionStatement > AssignmentExpression):not(ForStatement > AssignmentExpression)",
        message: "Assignment inside an expression is prohibited.",
      }, {
        selector: "ImportDeclaration[importKind='type']",
        message: "import type statements are prohibited. Import types just by name.",
      }, {
        selector: "ImportSpecifier[importKind='type']",
        message: "Inline type imports are prohibited. Import types just by name.",
      }],
      "@rprtr258/no-boolean-literal-compare": "error",
      "@rprtr258/no-restating-comments": "error",
      "@rprtr258/no-unused-class-members": "error",
      "@rprtr258/comment-hygiene": "error",
      "@rprtr258/no-import-cycles": ["error"],
      "@typescript-eslint/array-type": "error",
      "@stylistic/indent": ["error", 2, {
        SwitchCase: 0,
        flatTernaryExpressions: true,
        offsetTernaryExpressions: true,
      }],
      "@stylistic/semi": ["error", "always"],
      "@stylistic/member-delimiter-style": ["error", {
        "multiline": {delimiter: "comma", requireLast: true},
        "singleline": {delimiter: "comma", requireLast: false},
      }],
      "import/extensions": ["error", "ignorePackages"],
      "@typescript-eslint/no-floating-promises": ["off"],
      "@typescript-eslint/no-misused-promises": ["off"],
      "@typescript-eslint/no-unused-vars": ["error", {argsIgnorePattern: "^_", ignoreRestSiblings: true}],
      "@typescript-eslint/strict-boolean-expressions": ["error", {
        allowNumber: false,
        allowString: false,
        allowAny: false,
        allowNullableBoolean: false,
        allowNullableEnum: false,
        allowNullableNumber: false,
        allowNullableObject: false,
        allowNullableString: false,
      }],
      "@typescript-eslint/no-unnecessary-condition": ["error", {"allowConstantLoopConditions": true}],
      "@typescript-eslint/no-non-null-assertion": "error",
      "@typescript-eslint/restrict-plus-operands": ["error", {
        allowAny: false,
        allowBoolean: false,
        allowNullish: false,
        allowNumberAndString: false,
        allowRegExp: false,
        skipCompoundAssignments: false,
      }],
      "@typescript-eslint/require-await": "off",
    },
  },
  ...vue.configs["flat/essential"],
  {
    files: ["**/*.vue"],
    languageOptions: {parser: vueParser, parserOptions: {parser: tseslint.parser}},
    rules: {"vue/multi-word-component-names": "off"},
  },
  {
    files: ["**/*.test.ts"],
    plugins: {jest},
    settings: {jest: {globalPackage: "bun:test"}},
    rules: {
      // bun-types types the async matchers (.rejects/.resolves) as void although
      // they return a promise at runtime (test.d.ts: rejects: Matchers<unknown>),
      // so: type-based no-floating-promises cannot see unawaited assertions and
      // type-based await-thenable false-positives on the correct `await`. The
      // syntactic valid-expect + alwaysAwait enforces the awaits instead.
      "jest/valid-expect": ["error", {alwaysAwait: true}],
      "@typescript-eslint/await-thenable": "off",
    },
  },
  {
    // Vue templates and CodeMirror call these methods outside the TS import graph.
    files: ["**/*.d.ts", "flatnotes/src/classes.ts", "flatnotes/src/editor/plugins/*.ts"],
    rules: {"@rprtr258/no-unused-class-members": "off"},
  },
  {
    files: ["**/*.md"],
    plugins: {"@rprtr258": personal},
    languageOptions: {parser: mdParser},
    rules: {"@rprtr258/comment-hygiene": ["error", {prose: true}]},
  },
  ...md,
]);
