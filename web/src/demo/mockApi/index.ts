/**
 * Demo-mode API: an axios adapter that answers every endpoint in docs/api.md
 * from the in-memory world. Loaded with a dynamic import only when
 * config.demo is on, so it never ships in the normal request path.
 *
 * Each resource file registers its routes when imported.
 * Import order is route priority: the adapter answers with the first match.
 */
import './me'
import './sites'
import './clients'
import './guards'
import './devices'
import './shifts'
import './attendance'
import './chain'
import './patrol'
import './incidents'
import './sos'
import './defects'
import './visitors'
import './media'
import './dashboard'
import './reports'
import './scorecard'
import './notifications'
import './payroll'
import './push'
import './settings'
import './ops'
import './audit'
import './flags'
import './system'
import './floorplans'
import './people'

export { demoMode, resetDemo, type DemoMode } from './core'
export { installDemoApi } from './adapter'
