import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import tseslint from 'typescript-eslint'

// Direct API helpers; only src/api/resources may import them.
const API_HELPER_PATTERNS = [{
  group: ['**/api/client', '**/api/client.ts', '**/api/client.js', '**/api/paging', '**/api/paging.ts', '**/api/paging.js'],
  importNames: ['default', 'apiGet', 'apiGetPage'],
  message: 'Call the API through src/api/resources (TAQ-100).',
}]

export default tseslint.config(
  { ignores: ['dist', 'node_modules', 'public'] },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      ecmaVersion: 2020,
      globals: globals.browser,
    },
    plugins: {
      'react-hooks': reactHooks,
      'react-refresh': reactRefresh,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_' }],
    },
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    ignores: ['src/api/**', 'src/demo/**', 'src/bootstrap/**', 'src/test/**', '**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': ['error', {
        paths: [{ name: 'axios', allowTypeImports: true, message: 'Call the API through src/api/resources (TAQ-100).' }],
        patterns: [...API_HELPER_PATTERNS, { group: ['axios/*'], allowTypeImports: true, message: 'Call the API through src/api/resources (TAQ-100).' }],
      }],
      'no-restricted-syntax': ['error',
        { selector: "CallExpression[callee.name='fetch']", message: 'Call the API through src/api/resources (TAQ-100).' },
        { selector: "MemberExpression[property.name='fetch'][object.name=/^(window|globalThis|self)$/]", message: 'Call the API through src/api/resources (TAQ-100).' },
        { selector: "MemberExpression[computed=true][property.value='fetch'][object.name=/^(window|globalThis|self)$/]", message: 'Call the API through src/api/resources (TAQ-100).' },
        { selector: "ImportExpression[source.value=/api\\/(client|paging)(\\.[jt]s)?$/]", message: 'Call the API through src/api/resources (TAQ-100).' },
        // Only resource keys pass: x.key, x.site(id), x.list().queryKey.
        {
          selector: "Property[key.name='queryKey']:not([value.type='MemberExpression']):not([value.type='CallExpression'][value.callee.type='MemberExpression'])",
          message: 'Build query keys in src/api/resources (TAQ-100).',
        },
      ],
    },
  },
  // Uses axios.isAxiosError as a value to map API errors: exempt from the axios ban only.
  { files: ['src/i18n/errors.ts'], rules: { 'no-restricted-imports': ['error', { patterns: API_HELPER_PATTERNS }] } },
)
