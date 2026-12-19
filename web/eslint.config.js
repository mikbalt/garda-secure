import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import tseslint from 'typescript-eslint'

// Files that still call the API inline. Each TAQ-100 conversion PR deletes its lines; the last one deletes this list and its block.
const UNCONVERTED = [
  'src/components/MediaPhoto.tsx',
  'src/components/RecordChain.tsx',
  'src/components/SosBanner.tsx',
  'src/hooks/useActiveSos.ts',
  'src/hooks/useGuards.ts',
  'src/hooks/usePatrolLive.ts',
  'src/hooks/useSetupProgress.ts',
  'src/lib/push.ts',
  'src/pages/Attendance.tsx',
  'src/pages/Audit.tsx',
  'src/pages/Dashboard.tsx',
  'src/pages/Flags.tsx',
  'src/pages/Guards.tsx',
  'src/pages/Incidents.tsx',
  'src/pages/Notifications.tsx',
  'src/pages/Onboarding.tsx',
  'src/pages/Patrol.tsx',
  'src/pages/Settings.tsx',
  'src/pages/attendance/DailyTab.tsx',
  'src/pages/attendance/HistoryDrawer.tsx',
  'src/pages/attendance/OverrideModal.tsx',
  'src/pages/attendance/ReviewTab.tsx',
  'src/pages/guards/GuardModal.tsx',
  'src/pages/guards/PinModal.tsx',
  'src/pages/incidents/DefectsTab.tsx',
  'src/pages/incidents/IncidentDrawer.tsx',
  'src/pages/incidents/IncidentsTab.tsx',
  'src/pages/incidents/SosTab.tsx',
  'src/pages/incidents/VisitorDrawer.tsx',
  'src/pages/incidents/VisitorsTab.tsx',
  'src/pages/notifications/DeviceList.tsx',
  'src/pages/notifications/Preferences.tsx',
  'src/pages/patrol/LiveTab.tsx',
  'src/pages/patrol/RegenerateQr.tsx',
  'src/pages/patrol/RouteEditor.tsx',
  'src/pages/patrol/RoutesTab.tsx',
  'src/pages/patrol/SessionDrawer.tsx',
  'src/pages/patrol/SessionsTab.tsx',
  'src/pages/patrol/plan/FloorplansCard.tsx',
  'src/pages/patrol/plan/PlanImage.tsx',
  'src/pages/patrol/plan/floorplans.ts',
  'src/pages/reports/ComplianceReport.tsx',
  'src/pages/reports/DailyReport.tsx',
  'src/pages/reports/ExportAuditReport.tsx',
  'src/pages/reports/IncidentReport.tsx',
  'src/pages/reports/KpiReport.tsx',
  'src/pages/reports/MonthlyReport.tsx',
  'src/pages/reports/PatrolReport.tsx',
  'src/pages/reports/ScorecardReport.tsx',
  'src/pages/reports/ShareButton.tsx',
  'src/pages/reports/payroll/MonthlyPayrollReport.tsx',
  'src/pages/reports/payroll/OverrideModal.tsx',
  'src/pages/schedules/RosterTab.tsx',
  'src/pages/schedules/ShiftModal.tsx',
  'src/pages/schedules/TemplateModal.tsx',
  'src/pages/schedules/TemplatesTab.tsx',
  'src/pages/settings/ChannelsTab.tsx',
  'src/pages/settings/LogTab.tsx',
  'src/pages/settings/PayrollTab.tsx',
  'src/pages/settings/RuleBoard.tsx',
  'src/pages/settings/payroll/TemplateEditor.tsx',
  'src/pages/settings/payroll/TemplatesList.tsx',
]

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
        patterns: API_HELPER_PATTERNS,
      }],
      'no-restricted-syntax': ['error',
        { selector: "CallExpression[callee.name='fetch']", message: 'Call the API through src/api/resources (TAQ-100).' },
        { selector: "MemberExpression[property.name='fetch'][object.name=/^(window|globalThis|self)$/]", message: 'Call the API through src/api/resources (TAQ-100).' },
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
  { files: UNCONVERTED, rules: { 'no-restricted-imports': 'off', 'no-restricted-syntax': 'off' } },
)
