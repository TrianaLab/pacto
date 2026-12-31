// In-page visual QA detectors. Returns [{cat, el, msg}].
// the refusal catalog's codes (raw-code); raw-code.mjs fails when they drift from docs/refusal-reference.md
window.__vqaCodes = new Set('ACCOUNTS_UNCHECKED ACCOUNT_EXCLUDED ADAPTERS_MUST_FOLLOW ADAPTER_PARTIAL_COVERAGE ALLOWED_LIST_UNCHECKED AVAILABILITY_UNCHECKED AcceptNothingProposed ActorMismatch AdapterCoreUnmapped AdapterFieldTargetInvalid AdapterInterfaceMismatch AdapterKeyConflict AdapterNotConformant AdapterOutputMissing AdapterOutputUndeclared AdoptionDeclarationInvalid AdoptionSourceMismatch AdoptionTargetAmbiguous AgentsMayNotApprove AllowanceExceeded AlreadyDeclared AlreadyShipped AmbiguousStage ApplierConflict ApplierOutsideStageNamespace ApplierOverlap ApplierUnknown ApproveFromCLI ApproverMismatch ApproverUnverified ArgumentInvalid ArtifactRepositoryShared AskedAgain AttachmentNotAccepted AuthTimeUnavailable BackupNotAllowed BaselineNeedsMigration BearerRefused BindingNeedsPerson BlockCycle BlockInUse BlockPublisherNotTrusted BlockRefNotPinned BlockSignatureUnverified BlockUndecodable BreakGlassCredentialRefused BreakNotAnnounced BudgetExceeded BuildOutputNotIgnored BuilderMissing BundleRepoMismatch CERTIFICATE_NEVER_SERVED CERTIFICATE_UNATTACHED COMPOSITES_UNCHECKED CallFailed CannotUpdateWorkload CatalogInUse CauseUnconfirmed CheckoutNotClean ClaimRepositoryInferred ClassNotOffered ClusterInterfaceMissing ClusterKeyMismatch ClusterNeedsStage ClusterNotReviewable ClusterRefused ClusterReviewFailed ClusterUnknown ClusterUnreachable ConformanceUnknown ConnectionContainerAmbiguous ConnectionContainersUnread ConnectionEnvInvalid ConnectionNowPart ConnectionOutputsUndeclared ConnectionSecretUnread ConsumerPolicyFailed ContractInvalid ControllerOutOfBounds CursorExpired CursorInvalid DATA_KEPT DEPENDENCY_OFFERING_UNCHECKED DecisionsNotServed DeclarationReplayed DefaultOutOfRange DeliveryNotEnabled DeliveryNotInstalled DependencyRangeBroken DestructiveNeedsPerson DigestRequired DraftMoved DraftNotFound DraftNotOffered ENVIRONMENT_OFFERING_NOT_CLUSTER EXTENSION_NOT_APPLIED EXTENSION_NOT_PORTABLE EgressUnenforceable EnvironmentDeleteNeedsPerson EnvironmentInUse EnvironmentNeedsPlatform EnvironmentNotDeclared EnvironmentSelfUpstream ErrorBudgetLow ErrorBudgetUnknown EvidenceUnsigned ExceptionNotFound ExecuteNeedsStdio ExportClusterUnreachable ExportNeedsPerson ExtensionOwnerMismatch ExtensionRequired ExtensionShadowsCore ExternalMismatch ExternalUnknown FailedDigest FederationCycle FederationDepthExceeded FeedbackRateLimited FieldNotAcceptable FluxSignatureUnsupported ForeignWriter FreshLoginRequired GateAlreadyOnStep GateFailed GateNotReachable GateRemoved GatewayCertMissing GatewayNotRunning GatewayUnknown GitHostUnknown GitTokenMissing GoldenPathInUse GoldenPathNotDeclared GoldenPathRefNotPinned GoldenPathUnknown GuaranteeUnmet HandoffOutOfScope HandoffRepositoryNotAllowed HostHeld HostNeedsDnsRecord HostNotAllowed HostsDisagree IdentityProviderNotAllowed IdentityRequired IndexMissing InstallerAccountRefused IntentRequired InterfaceInvalid InterfaceNotServed InterfaceTaxonomyUnknown InterfaceUnavailable InvalidDigest InvalidRecord IssuerNotAccepted IssuerNotAllowed LIMITS_UNCHECKED LadderCycle LadderInUse LadderNotLinear LadderUnassigned LevelMoved LifecycleInvalid LifecycleNotFound LifecycleUnresolved LiveTestNeedsLocalCredentials LocalReference LockMismatch LoginNotConfigured LoginRequired ManifestRefused MemberNotPlaced MemberRecorderUnknown MemberRequestNeedsPerson MemberTakesNoRequests NEEDS_PACTO_2_6 NameInvalid NameTaken NamespaceNotOwned NeedsApproval NoApprovalRights NoBackup NoEgressTarget NoMembers NoObservedDigest NoOwnerTeam NoPortForPolicy NoPrincipal NoPublisher NoRegistry NoSignedBundle NoStage NoUpstreamRecords NotADecision NotAMember NotAPerson NotAllowed NotAllowedHere NotForThisCluster NotFound NotHeld NotPermitted NotPublished NotYourTeam NothingToChange NothingToUndo OFFERING_NOT_PORTABLE OWNER_POLICY_UNVERIFIED OWNER_SIGNER_NOT_ALLOWED OWNER_SIGNER_NOT_PERSON OWNER_SIGNER_UNVERIFIED ObjectNotLabeled OfferingAcceptanceUnknown OfferingClaimsDirectly OfferingInUse OfferingInvalid OfferingMismatch OfferingNotAccepted OfferingRefNotPinned OfferingSchemaOpen OfferingSourceInvalid OfferingSourceUnverified OfferingWithoutProducer OperationInvalid OriginUpgradeConflict OtherEnvironmentValues OtherIntent OutOfScope OutsideAllowlist OverlayWidens OverrideFromCLI OwnChange OwnerRequired PLACEMENT_HAND_WRITTEN ParameterNotBelow ParameterNotDeclared ParameterOutOfRange ParameterPrivileged ParameterRequired ParameterSensitive PermissionCheckFailed PersonSigningUnavailable PlacementUnknown PlanStale PlannedOnCheckout PointerBusy PointerGuarded PointerMoved PolicyUnknown PostQuantumSignatureRequired ProducerNeedsPerson ProducerNotFound ProducerNotInstalled ProducerResourceNotAllowed ProducerVersionMissing PromotionOwned ProviderCannotSatisfy ProviderConfigMissing ProvisionFromMoved ProvisionNotRunning ProvisionTooLarge PublicGatewayWithoutTLS PublicRouteWithoutTLS PublishSectionMissing PullRequestFailed PullRequestNeedsLocalToken RangeNotProposed RangePolicyFailed RawInfraInArtifact ReadOnlyProfile ReasonRequired RecordsUnreadable Refused RegistryUnreadable RemoteClusterReadOnly RenderDiffers ReplicasNeedPersistence RepositoryOutsideRegistry RepositoryUnconfirmed RepositoryUnknown RequestExpired RestoreNotAllowed ReviewFailed RevisionMissing RoutePortNotAnInterface RouteServesNoEnvironment SBOMNotProduced SECRET_VALUE_UNCHECKED STAGE_HAND_WRITTEN STAGE_UNREAD STATE_STILL_STATELESS SandboxInProduction ScanTooOld SchemaFileMissing SchemaTooLarge SecretInBlock SelfPrincipal ServiceExists SettingNeedsPerson SignInLinkNeedsDashboardToken SignInLinkReadsFleet SignerNotAllowed SignerUnavailable SignerUnverified SigningNeedsTransparencyLog SlotRequired SlotTypeMismatch SourceNotAllowedByProject SourceNotMediated SourceOwnedByParent SourceURLHasCredentials StageFrozen StageOrMembers StagePaused StaticCredentialsRefused StorageLocationNotAllowed TargetNotAllowed TemplateCatalogUnavailable TemplateCatalogUnset TemplateFileSensitive TemplateNotFound TemplateSourceUnverified TierNotTunable TokenAudienceRequired TooLate ToolNotGranted UIExposedWithoutLogin UnboundRollback UnknownType UnknownVersion Unplannable UseNotAllowed VersionBumpRequired VersionConflict VersionInUse VersionOutOfRange VersionRequired VulnerabilityBlocksPromotion VulnerabilityUnknown WAVES_MISMATCH WaveFailed WavePending WavesUnknown WorkloadAmbiguous WorkloadNeedsTls WorkloadNotFound WouldDenyObservedFlow WrapValuesUnobservable WrapWouldChangeWorkload WrittenByPacto WrittenOutsideBlock WrongFacet'.split(' '));
// the one list of raw forms (src/app/kit/rawforms.ts, copied in; raw-text.detector.test.ts fails when it drifts): raw-id reads it
window.__rawForms = [["query string","(?<![\\w/?#=&%.-])[a-z][\\w.]*=[^\\s&,;]*&[a-z][\\w.]*="],["digest","\\bsha256:[0-9a-f]{6,}"],["k8s principal","\\bsystem:serviceaccount:"],["prefixed identity","\\b(?:oidc|email|user):[^\\s]"],["freeze object name","\\b[a-z][\\w-]*-(?:freeze|pause)-[0-9a-f]+:\\s"],["UPPER_SNAKE enum","\\b[A-Z][A-Z0-9]+(?:_[A-Z0-9]+)+\\b"],["doubled label","\\b([A-Za-z][a-z]{2,}(?: [a-z]+)?) \\1\\b"],["percent-encoding","%[0-9A-Fa-f]{2}"],["media type","application\\/vnd\\."],["API path","(?:^|[\\s(\"'])\\/api\\/"],["field path","\\w\\[name="],["indexed field path","\\b(?:interfaces|dependencies|configurations|policies|environments|gates|stages|values)\\[\\d+\\]"],["value path","(?<![\\w./:@#-])(?:(?:environments|adapters)\\[[^\\]\\s]+\\]\\.|adapters\\.[a-z0-9-]+\\.)?(?:values|adapterValues|spec)\\.(?!(?:ya?ml|json|md|txt|tgz)\\b)[A-Za-z_][\\w-]*"],["contract key","\\bowner\\.team\\b"],["CI signer","\\brepo:[^\\s]+:ref:"],["gate key","\\bgates? (?:vuln|person|waves|soak)\\b|\\b(?:vuln|person|waves|soak) gate\\b"],["ticket id","\\b(?:unified audit|cold test)\\b|\\bR\\d{1,2}-\\d{1,3}\\b|\\bRC\\d{1,3}\\b"],["blocker code","(?:^|[:.;(]\\s*)(?:no|needs|missing|undeclared|unlabelled)-[a-z]+(?:-[a-z]+)*:\\s"],["operation type key","\\b[a-z]+\\.pacto\\.trianalab\\.io\\/[a-z]"],["workload key","\\b[a-z0-9-]+\\/(?:Deployment|StatefulSet|DaemonSet|CronJob|Job|Pod|ReplicaSet)\\/[a-z0-9]"],["schema message","\\bexpected (?:length|number|required property|value|string|array|object|boolean|integer)\\b"],["key placeholder","\\.<[a-z][A-Za-z]*>"],["field key","(?<![\\w./:@#&=-])(?:[a-z]+[A-Z][a-zA-Z]*\\.[a-z][a-zA-Z]*|[a-z][a-zA-Z]*\\.[a-z]+[A-Z][a-zA-Z]*)(?![\\w/@&=-]|\\.\\w)|(?<![\\w./:@#&='\"-])[a-z]+(?:[A-Z][a-z0-9]+)+(?![\\w/@&='\"-]|\\.\\w)"],["tag plus action","\\b\\d+\\.\\d+\\.\\d+-[a-z]+(?:ed|drew)-\\d+\\b"],["doubled state word","\\b(?:[Uu]nknown[:,]?\\s+unknown|[Kk]nown[:,]?\\s+known|[Ll]oading[:,]?\\s+loading|[Uu]navailable[:,]?\\s+unavailable|[Pp]ending[:,]?\\s+pending|[Ss]tale[:,]?\\s+stale|[Hh]eld[:,]?\\s+held)\\b"],["namespaced object key","\\b(?:Application|Kustomization|HelmRelease|OCIRepository|GitRepository)\\s+[a-z0-9][a-z0-9-]*\\/[a-z0-9][a-z0-9.-]*"],["made-up gate name","\\b(?:approval|readiness|impact|window|progressive|runtime|policy|external)-into-[a-z0-9]"],["draft tag","\\b(?:draft-\\d+-[a-z]+-\\d+|\\d+\\.\\d+\\.\\d+-(?:asked|saved|accepted|requested)-\\d+)\\b"],["CLI command","(?<![\\w/.-])pacto (?:block|cluster|ci|delivery|fleet|publish|init|validate|login) [a-z]"]].map(([n, s]) => [new RegExp(s), n]);
// a drawing's label inside a hidden group (an iso stage framed far out hides its names: .lod-far .pl { display: none })
// answers checkVisibility() true in Chromium, yet draws no box: every detector here read 480 hidden names as 2.8px tiny
// text. Shown is drawn, for every rule and every job that loads this file: an SVG shape or text with no box is not shown
if (typeof SVGGraphicsElement === 'function' && !Element.prototype.__vqaVis) { const cv = Element.prototype.checkVisibility; if (cv) { Element.prototype.checkVisibility = function (o) { return cv.call(this, o) && !(this instanceof SVGGraphicsElement && !(this instanceof SVGSVGElement) && !this.getClientRects().length); }; Element.prototype.__vqaVis = true; } }
window.__vqa = function () {
  const F = []; const seenKey = new Set();
  const REP = []; window.__vqaReports = REP; // report-only categories (*-report) never fail a check; vqa.mjs lists them
  // a pending category (window.__vqaPending) reports in every job and fails only in the jobs that own it; the preview-1
  // fix batch emptied the default, so raw-code, dead-end and the layout rules fail in every job
  // raw-id and code-btn (unified audit round 1) fail in every job: lane 3 cleared their last hits (the Settings version
  // chip, Build > Registry's signers, the drill's code row, a producer's declaration on Sources)
  // disabled-why (R11-16) reports in every job but its own (disabled-why.mjs, whose paths-lib sets __vqaPending = [])
  const PEND = new Set(window.__vqaPending ?? ['disabled-why']);
  const add = (cat, el, msg) => { const d = desc(el); const k = cat + '|' + d + '|' + msg.replace(/\d+/g, '#'); if (seenKey.has(k)) return; seenKey.add(k); (/-report$/.test(cat) || PEND.has(cat) ? REP : F).push({ cat, el: d, msg }); };
  const desc = (el) => { if (!el || el.nodeType !== 1) return '?'; const c = (typeof el.className === 'string' ? el.className : el.getAttribute('class') || '').trim().split(/\s+/).filter(Boolean).slice(0, 3).join('.'); let host = el.parentElement; let hp = ''; for (let i = 0; host && i < 3; i++, host = host.parentElement) { const hc = (typeof host.className === 'string' ? host.className : host.getAttribute('class') || '').trim().split(/\s+/)[0]; if (host.id || hc) { hp = (host.id ? '#' + host.id : '.' + hc) + ' > '; break; } } const t = (el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40); return `${hp}${el.tagName.toLowerCase()}${el.id ? '#' + el.id : ''}${c ? '.' + c : ''} "${t}"`; };
  const de = document.documentElement; const vw = de.clientWidth;
  if (de.scrollWidth > vw + 1) add('hscroll', de, `page scrollWidth ${de.scrollWidth} > ${vw}`);
  for (const sl of document.querySelectorAll('select')) if (!sl.classList.contains('dd-native') && sl.checkVisibility() && getComputedStyle(sl).colorScheme === 'normal') add('native-select', sl, 'native select with the OS popup');
  // stretched-group: a control group (segmented, tabs, toggles, chip rows) whose box runs far past its buttons, or one button stretched next to its siblings.
  for (const g of document.querySelectorAll('[role=tablist],[role=radiogroup],[role=group],[role=toolbar],.seg,.tabs,.btn-group,.segmented,.toggle-group')) {
    if (!g.checkVisibility()) continue; const kids = [...g.children].filter((k) => k.checkVisibility() && /^(BUTTON|A|LABEL|INPUT)$/.test(k.tagName)); if (kids.length < 2) continue;
    const gs = getComputedStyle(g); const boxed = parseFloat(gs.borderLeftWidth) > 0 || (gs.backgroundColor !== 'rgba(0, 0, 0, 0)' && gs.backgroundColor !== 'transparent');
    const r = g.getBoundingClientRect(); const right = Math.max(...kids.map((k) => k.getBoundingClientRect().right)); const left = Math.min(...kids.map((k) => k.getBoundingClientRect().left));
    if (boxed && r.width - (right - left) > 48) add('stretched-group', g, `group box ${Math.round(r.width)}px but its ${kids.length} controls span ${Math.round(right - left)}px`);
    const ws = kids.map((k) => k.getBoundingClientRect().width).sort((a, b) => a - b); const med = ws[Math.floor(ws.length / 2)];
    for (const k of kids) { const w = k.getBoundingClientRect().width; if (w > med * 2.5 && w - med > 80) add('stretched-group', k, `control ${Math.round(w)}px wide next to siblings of ${Math.round(med)}px`); }
  }
  // sibling-button-mismatch: within one action group, every non-primary button shares border, radius, height and font size
  // (a destructive confirm, .danger, is the group's emphasised action as .primary is);
  // a text-looking button beside bordered ones fails (a real link styled as a link is fine). A menu's list (.ovm-l) is a
  // column of borderless items that wrap to their text, not a row of actions.
  { const groups = new Set(); for (const bt of document.querySelectorAll('button, a.btn, summary.btn')) { if (!bt.checkVisibility() || bt.closest('[data-vqa-overlay], .dd-lb, .lbx-pop, [role=menu], .ovm-l, [role=listbox], svg, .mt-map, .tabs, .seg, .pager')) continue; const holder = bt.parentElement?.classList.contains('ap') ? bt.parentElement.parentElement : bt.parentElement; if (holder) groups.add(holder); }
    for (const g of groups) { const items = [...g.children].map((c) => (c.classList.contains('ap') ? c.querySelector(':scope > button') : c)).filter((c) => c && c.checkVisibility() && (c.matches('button, a.btn, summary.btn')) && !c.matches('.primary, .danger, .linkb, .icon-btn, .apv, [role=tab], [role=option], .chip, .tk, .lm-g, .mt-gate, .ch-blk, .ch-ref, .src-c, .src-n, .sm-core'));
      if (items.length < 2) continue;
      // a joined control (buttons touching, with dividers and outer-only radius) only has to match height and font size; a selected toggle may change its border colour
      const RS = items.map((el) => el.getBoundingClientRect()); const joined = RS.every((r, i) => !i || Math.min(Math.abs(r.left - RS[i - 1].right), Math.abs(r.top - RS[i - 1].bottom)) <= 1);
      const wraps = (el) => { const rg = document.createRange(); rg.selectNodeContents(el); const T = [...rg.getClientRects()].filter((r) => r.width > 0.5).map((r) => r.top); return T.length > 1 && Math.max(...T) - Math.min(...T) > 8; };
      const sig = (el) => { const cs = getComputedStyle(el); const tx = el.textContent.trim(); const icon = cs.fontSize === '0px' || !tx || /^[^\p{L}\p{N}]$/u.test(tx); const selected = el.matches('[aria-pressed=true], [aria-current]:not([aria-current=false]), [aria-selected=true], [aria-checked=true], .on, .sel, .active, .cur');
        return [joined ? '*' : cs.borderTopWidth, joined ? '*' : cs.borderTopStyle, joined || selected ? '*' : cs.borderTopColor, joined ? '*' : cs.borderTopLeftRadius, wraps(el) ? '*' : Math.round(el.getBoundingClientRect().height), icon ? '' : cs.fontSize].join('|'); }; // a label that wraps to a second line (a narrow screen) grows the button with its text: its height is no style to match // an icon-only button (or a one-glyph label like + or −) has no font size to match
      const S = items.map(sig); const count = {}; S.forEach((x) => (count[x] = (count[x] || 0) + 1)); const major = Object.entries(count).sort((a, b) => b[1] - a[1])[0][0];
      const same = (x, y) => { const A = x.split('|'), B = y.split('|'); return A.every((v, k) => v === B[k] || v === '*' || B[k] === '*' || (k === 5 && (!v || !B[k]))); }; const FN = ['border width', 'border style', 'border colour', 'radius', 'height', 'font size']; items.forEach((el, i) => { if (!same(S[i], major)) { const A = S[i].split('|'), B = major.split('|'); add('sibling-button-mismatch', el, `differs from its sibling buttons: ${A.map((v, k) => (v !== B[k] && v !== '*' && B[k] !== '*' && !(k === 5 && (!v || !B[k])) ? `${FN[k]} ${v} vs ${B[k]}` : '')).filter(Boolean).join(', ')}`); } }); } }
  // unthemed-field: EVERY native form control (all input types, select, textarea, button, progress, meter, file selector) must not keep the browser's default look.
  {
    const TYPES = ['text','search','number','email','url','tel','password','date','datetime-local','time','month','week','color','range','file','checkbox','radio'];
    const ua = window.__vqaUA2 || (() => { const f = document.createElement('iframe'); f.style.cssText = 'position:absolute;inset-inline-start:-9999px;inline-size:10px;block-size:10px'; document.body.appendChild(f);
      const d = f.contentDocument; d.open(); d.write('<!doctype html><body>' + TYPES.map((t) => `<input type="${t}">`).join('') + '<select><option>a</option></select><textarea></textarea><button>b</button><progress value="1" max="2"></progress><meter value="1" max="2"></meter></body>'); d.close();
      const w = f.contentWindow; const sig = (el, pseudo) => { const st = w.getComputedStyle(el, pseudo); return { bg: st.backgroundColor, bs: st.borderTopStyle, bc: st.borderTopColor, ff: st.fontFamily, ac: st.accentColor, ap: st.appearance }; };
      const r = {}; d.querySelectorAll('input').forEach((i) => { r['input:' + i.type] = sig(i); if (i.type === 'file') r['file-btn'] = sig(i, '::file-selector-button'); });
      for (const t of ['select', 'textarea', 'button', 'progress', 'meter']) r[t] = sig(d.querySelector(t)); f.remove(); return (window.__vqaUA2 = r); })();
    const dark = document.documentElement.dataset.theme === 'dark'; const bodyFF = getComputedStyle(document.body).fontFamily;
    const ctls = [...document.querySelectorAll('input:not([type=hidden]),select,textarea,button,progress,meter')].filter((el) => el.checkVisibility() && !el.closest('[data-vqa-overlay]') && !el.classList.contains('dd-native'));
    for (const el of ctls) {
      const tag = el.tagName.toLowerCase(); const key = tag === 'input' ? 'input:' + (el.type || 'text') : tag; const u = ua[key]; if (!u) { add('unthemed-field', el, `control type ${key} has no theme rule known to the detector`); continue; }
      const st = getComputedStyle(el); const typ = el.type;
      if (['checkbox', 'radio', 'range', 'progress', 'meter'].includes(typ) || tag === 'progress' || tag === 'meter') {
        if (st.appearance !== 'none' && st.accentColor === u.ac) add('unthemed-field', el, `${key} keeps the browser accent (set accent-color to the theme or draw it)`); continue; }
      if (typ === 'file') { const fb = getComputedStyle(el, '::file-selector-button'); if (fb.backgroundColor === ua['file-btn'].bg && fb.borderTopStyle === ua['file-btn'].bs) add('unthemed-field', el, 'file selector button keeps the browser look'); continue; }
      if (st.backgroundColor === u.bg && st.borderTopStyle === u.bs && st.appearance !== 'none' && !(tag === 'button' && st.backgroundColor === 'rgba(0, 0, 0, 0)')) add('unthemed-field', el, `${key} keeps the browser look (background ${st.backgroundColor}, ${st.borderTopStyle} border)`);
      else if (st.borderTopStyle === 'inset' || st.borderTopStyle === 'outset') add('unthemed-field', el, `${key} browser-default ${st.borderTopStyle} border`);
      else if (st.fontFamily === u.ff && u.ff !== bodyFF) add('unthemed-field', el, `${key} browser-default font ${st.fontFamily}`);
      else if (dark && /^(date|datetime-local|time|month|week|color|number|search|select)$/.test(typ || tag) && !/dark/.test(st.colorScheme)) add('unthemed-field', el, `${key} without color-scheme dark (native popup or spinner stays light)`);
    }
  }
  const dlgOpen = document.querySelector('#dlg-root .dlg, #app .drawer');
  const scope = dlgOpen ? [dlgOpen.closest('#dlg-root') || dlgOpen] : [document.body];
  const vis = (el) => el.checkVisibility ? el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) : !!el.getClientRects().length;
  const csCache = new Map(); const cs = (el) => { let s = csCache.get(el); if (!s) { s = getComputedStyle(el); csCache.set(el, s); } return s; };
  const isScroller = (el, axis) => { const o = cs(el)[axis === 'x' ? 'overflowX' : 'overflowY']; return (o === 'auto' || o === 'scroll') && (axis === 'x' ? el.scrollWidth > el.clientWidth + 1 : el.scrollHeight > el.clientHeight + 1); };
  const inScroller = (el, axis) => { for (let a = el; a && a !== document.body; a = a.parentElement) if (isScroller(a, axis)) return true; return false; };
  const srOnly = (el) => { for (let a = el; a && a !== document.body; a = a.parentElement) { const r = a.getBoundingClientRect(); if (r.width <= 2 && r.height <= 2) return true; const s = cs(a); if (s.clip && s.clip !== 'auto' && s.position === 'absolute') return true; } return false; };
  const atoms = [];
  const isect = (a, b) => { const l = Math.max(a.left, b.left), t = Math.max(a.top, b.top), r = Math.min(a.right, b.right), bt = Math.min(a.bottom, b.bottom); return r - l > 0.5 && bt - t > 0.5 ? { left: l, top: t, right: r, bottom: bt, width: r - l, height: bt - t } : null; };
  const clipRect = (el) => { let R = null; for (let a = el; a && a !== document.body; a = a.parentElement) { if (a instanceof SVGElement && a.tagName !== 'svg') continue; const s = cs(a); if (/hidden|clip|auto|scroll/.test(s.overflowX + s.overflowY)) { const r = a.getBoundingClientRect(); R = R ? isect(R, r) || { left: 0, top: 0, right: 0, bottom: 0 } : r; } if (s.position === 'fixed') break; } return R; };
  const ellipsisWorks = (s, dir) => s.textOverflow === 'ellipsis' && !/flex|grid/.test(s.display) && dir !== 'left';
  // 1) text spill/clip/truncation
  for (const root of scope) {
    const tw = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (n.data.trim() ? 1 : 2) });
    for (let n; (n = tw.nextNode());) {
      const pe = n.parentElement; if (!pe || pe.closest('script,style,textarea,noscript,title,option,[hidden],template,[data-vqa-overlay],svg.iso-svg')) continue; // svg.iso-svg: the isometric stages' labels are skewed quads, checked on their true shape by e2e/iso-overlap.ts (#600 M15e) // [data-vqa-overlay]: an aria-hidden highlight layer that mirrors a textarea's own text
      if (!vis(pe)) continue; if (srOnly(pe)) continue;
      const r = document.createRange(); r.selectNodeContents(n); const rects = [...r.getClientRects()].filter((x) => x.width > 0.5 && x.height > 0.5); if (!rects.length) continue;
      const svgText = pe.closest('svg');
      const clipR = clipRect(pe); for (const x0 of rects) { const x = clipR ? isect(x0, clipR) : x0; if (x) atoms.push({ r: x, el: pe, svg: !!svgText }); }
      if (svgText) continue;
      let c = pe; while (c && c !== document.body && /^(inline|contents)$/.test(cs(c).display)) c = c.parentElement;
      if (!c) continue;
      const cr = c.getBoundingClientRect(); const s = cs(c);
      const L = cr.left + c.clientLeft - 1, R = cr.left + c.clientLeft + c.clientWidth + 1, T = cr.top + c.clientTop - 1, B = cr.top + c.clientTop + c.clientHeight + 1;
      let over = 0, dir = '';
      for (const x of rects) { if (x.right > R) { over = Math.max(over, x.right - R); dir = 'right'; } if (x.left < L) { over = Math.max(over, L - x.left); dir = 'left'; } if (x.bottom > B && c.clientHeight) { over = Math.max(over, x.bottom - B); dir = dir || 'bottom'; } }
      if (over > 1) {
        if (inScroller(c, dir === 'bottom' ? 'y' : 'x')) continue;
        const hidden = /hidden|clip/.test(s.overflowX + s.overflowY);
        // an ellipsis counts only where it can paint: a block box whose line is cut at its inline end (#600 M16 13b-1: a
        // flex button with the ellipsis rule cut its label on both edges, and the title it carried hid the cut)
        if (hidden && ellipsisWorks(s, dir) || s.webkitLineClamp && s.webkitLineClamp !== 'none') { if (!c.closest('[title]') && !c.querySelector('[title]') && !pe.closest('[title]')) add('trunc-no-title', c, `ellipsis without title (${Math.round(over)}px hidden)`); }
        else add(hidden ? 'clip' : 'spill', c, `text ${dir} by ${Math.round(over)}px` + (s.textOverflow === 'ellipsis' ? ` (ellipsis never paints: display ${s.display}, white-space ${s.whiteSpace})` : ''));
      }
    }
    // controls as atoms
    for (const el of root.querySelectorAll('button, input:not([type=hidden]), select, textarea, img, [role=button], .st, .chip, .badge, .prov')) { if (!vis(el) || srOnly(el) || el.closest('[data-vqa-overlay]')) continue; /* a layer under an open panel (inert) is no control */ const r0 = el.getBoundingClientRect(); const cr0 = clipRect(el.parentElement); const r = cr0 ? isect(r0, cr0) : r0; if (r && r.width > 1 && r.height > 1) atoms.push({ r, el, ctl: true }); }
    // ellipsis elements truncated without title
    for (const el of root.querySelectorAll('*')) {
      const s = cs(el); if (s.textOverflow !== 'ellipsis' && (!s.webkitLineClamp || s.webkitLineClamp === 'none')) continue; if (!vis(el)) continue;
      if (s.textOverflow === 'ellipsis' && /flex|grid/.test(s.display) && el.scrollWidth > el.clientWidth + 1 && /hidden|clip/.test(s.overflowX)) { add('clip', el, `ellipsis on a ${s.display} box never paints (${el.scrollWidth}>${el.clientWidth}): the text is cut, title or not`); continue; }
      if (el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1) { if (!el.closest('[title]') && !el.querySelector('[title]') && !el.closest('a[aria-label],button[aria-label]')) add('trunc-no-title', el, `truncated ${el.scrollWidth}>${el.clientWidth}`); }
    }
  }
  // 2) overlaps between atoms of different elements (same layer)
  const layer = (el) => { for (let a = el; a && a !== document.body; a = a.parentElement) { const p = cs(a).position; if (p === 'fixed' || p === 'sticky' || (p === 'absolute' && (a.parentElement?.matches('details[open]') || a.matches('[role=tooltip]')))) return a; } return document.body; }; // an open disclosure's absolute panel, or a shown tooltip, is a popover: its own layer, over what it opens on
  const G = 64, grid = new Map();
  atoms.forEach((a, i) => { a.i = i; a.L = layer(a.el); for (let gx = Math.floor(a.r.left / G); gx <= Math.floor(a.r.right / G); gx++) for (let gy = Math.floor(a.r.top / G); gy <= Math.floor(a.r.bottom / G); gy++) { const k = gx + ',' + gy; (grid.get(k) || grid.set(k, []).get(k)).push(a); } });
  const done = new Set();
  for (const cell of grid.values()) for (let i = 0; i < cell.length; i++) for (let j = i + 1; j < cell.length; j++) {
    const a = cell[i], b = cell[j]; if (a.el === b.el || a.L !== b.L) continue; const k = a.i < b.i ? a.i + ':' + b.i : b.i + ':' + a.i; if (done.has(k)) continue; done.add(k);
    if (a.el.contains(b.el) || b.el.contains(a.el)) continue;
    const ox = Math.min(a.r.right, b.r.right) - Math.max(a.r.left, b.r.left), oy = Math.min(a.r.bottom, b.r.bottom) - Math.max(a.r.top, b.r.top);
    if (ox > 2 && oy > 2) {
      // visible at the centre? (ignore when something else covers it)
      const cx = Math.max(a.r.left, b.r.left) + ox / 2, cy = Math.max(a.r.top, b.r.top) + oy / 2; if (cx < 0 || cy < 0 || cx > vw || cy > innerHeight) { /* offscreen: still layout */ } else { const top = document.elementFromPoint(cx, cy); if (top && !a.el.contains(top) && !b.el.contains(top) && !top.contains(a.el) && !top.contains(b.el)) continue; }
      add('overlap', a.el, `overlaps ${desc(b.el)} by ${Math.round(ox)}x${Math.round(oy)}`);
    }
  }
  // 2b) drawings: a label never sits on a line that is not its own, and a node's name is never cut (the vulnerability ring, 2026-11-29)
  for (const root of scope) for (const svg of root.querySelectorAll('svg')) { if (!vis(svg) || svg.closest('[aria-hidden="true"], [inert], [data-vqa-overlay]')) continue;
    for (const t of svg.querySelectorAll('text.fn-l, text.fc-l')) { const s0 = t.textContent.trim(); if (/…$/.test(s0) && vis(t)) add('degenerate-labels', t, `a name cut in a drawing: "${s0.slice(0, 40)}" (widen the box or wrap the name)`); }
    const L = [...svg.querySelectorAll('line')].filter((l) => { const st = cs(l); return vis(l) && st.stroke !== 'none' && !/transparent|rgba\([^)]*,\s*0\)/.test(st.stroke) && +st.opacity > 0.05 && +st.strokeOpacity > 0.05 && parseFloat(st.strokeWidth) > 0.3; });
    if (!L.length) continue; const own = (t, l) => { const g = t.parentElement; return g !== svg && g.contains(l); };
    const segs = L.map((l) => { const m = l.getScreenCTM(); if (!m) return null; const p = (x, y) => new DOMPoint(x, y).matrixTransform(m); return { l, a: p(l.x1.baseVal.value, l.y1.baseVal.value), b: p(l.x2.baseVal.value, l.y2.baseVal.value) }; }).filter(Boolean);
    const cross = (p, q, r, u) => { const d = (q.x - p.x) * (u.y - r.y) - (q.y - p.y) * (u.x - r.x); if (!d) return false; const s1 = ((r.x - p.x) * (u.y - r.y) - (r.y - p.y) * (u.x - r.x)) / d, s2 = ((r.x - p.x) * (q.y - p.y) - (r.y - p.y) * (q.x - p.x)) / d; return s1 >= 0 && s1 <= 1 && s2 >= 0 && s2 <= 1; };
    for (const t of svg.querySelectorAll('text')) { if (!vis(t) || !t.textContent.trim()) continue; const r0 = t.getBoundingClientRect(); if (r0.width < 2) continue; const r = { l: r0.left + 1.5, t: r0.top + 1.5, r: r0.right - 1.5, b: r0.bottom - 1.5 };
      const C = [{ x: r.l, y: r.t }, { x: r.r, y: r.t }, { x: r.r, y: r.b }, { x: r.l, y: r.b }]; const inR = (p) => p.x > r.l && p.x < r.r && p.y > r.t && p.y < r.b;
      // the line shows under the label: at a point of the line inside the label, nothing opaque (a node box) is painted between them
      const occ = [...svg.querySelectorAll('rect, ellipse, circle, polygon, path')].filter((e) => { const st = cs(e); return vis(e) && st.fill !== 'none' && !/rgba\([^)]*,\s*0\)|transparent/.test(st.fill) && +st.fillOpacity > 0.3 && +st.opacity > 0.3; });
      const shows = ({ l, a, b }) => { const after = occ.filter((e) => l.compareDocumentPosition(e) & Node.DOCUMENT_POSITION_FOLLOWING && !e.contains(t)); // painted over the line (works off screen too)
        for (let k = 1; k < 160; k++) { const p = { x: a.x + (b.x - a.x) * k / 160, y: a.y + (b.y - a.y) * k / 160 }; if (!inR(p)) continue;
          if (!after.some((e) => { const m = e.getScreenCTM(); if (!m) return false; const q = new DOMPoint(p.x, p.y).matrixTransform(m.inverse()); return e.isPointInFill(q); })) return true; } return false; };
      const hit = segs.find((g) => !own(t, g.l) && (inR(g.a) || inR(g.b) || C.some((c, k) => cross(g.a, g.b, c, C[(k + 1) % 4]))) && shows(g));
      if (hit) add('overlap', t, `label "${t.textContent.trim().slice(0, 30)}" sits on a line (${desc(hit.l)}): move it clear of the line`); } }
  // 2c) chart-text-size (#600 M16 phase 13b-1): a chart or drawing scaled past its drawn size renders its words huge (the
  // Time to prod chart alone on a wide page read about 24px). Every svg text renders at 14px or less, measured as its
  // font size times the drawing's scale; a display figure (data-display: a ring's big number) keeps its own size, never
  // scaled up. The isometric stages (svg.iso-svg) engrave their platforms' names on purpose and fit the drawing to its box;
  // e2e/iso-overlap.ts checks their labels on their true shape.
  for (const root of scope) for (const t of root.querySelectorAll('svg text')) {
    if (!vis(t) || !t.textContent.trim() || t.closest('[aria-hidden="true"] svg, [data-vqa-overlay], svg.iso-svg')) continue;
    const m = t.getScreenCTM(); if (!m) continue;
    const fs = parseFloat(cs(t).fontSize), k = Math.hypot(m.a, m.b), px = fs * k;
    if (t.closest('[data-display]') ? k > 1.05 : px > 14.5) add('chart-text-size', t, `drawing text renders at ${px.toFixed(1)}px (font ${fs}px x scale ${k.toFixed(2)}): "${t.textContent.trim().slice(0, 30)}"`);
  }
  // R14-22 (RC39): no label under 8 px at any width (a builder label drawn at 6 px, the iso stages' names included), and no
  // control a dialog needs (a tick box, its primary action) starts below the fold of the screen it opens on
  for (const root of scope) for (const t of root.querySelectorAll('svg text, span, b, small, p, li, label, a, button, dt, dd, td, th')) {
    if (!vis(t) || t.closest('[aria-hidden="true"], [data-vqa-overlay], .visually-hidden') || ![...t.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim())) continue;
    let px = parseFloat(cs(t).fontSize); if (t.tagName.toLowerCase() === 'text') { const m = t.getScreenCTM(); if (!m) continue; px *= Math.hypot(m.a, m.b); }
    if (px > 0 && px < 8) add('tiny-text', t, `a label at ${px.toFixed(1)}px (8 px is the floor): "${t.textContent.trim().slice(0, 30)}"`); }
  for (const d of document.querySelectorAll('[role=dialog][aria-modal=true]')) { if (!vis(d)) continue;
    for (const c of d.querySelectorAll('input[type=checkbox], button.primary, [data-cf-publish]')) { if (!vis(c)) continue; const r = c.getBoundingClientRect();
      if (r.top >= innerHeight - 4) add('dialog-fold', c, `"${(c.textContent || c.getAttribute('aria-label') || c.closest('label')?.textContent || '').trim().slice(0, 40)}" starts ${Math.round(r.top - innerHeight)}px below the fold of its dialog`); } }
  // R14-24 (RC63): each action and status is said once per page: a sentence of five words or more drawn by two elements
  // (the certificate panel's 'Pacto does not edit your workload' twice, the ownership notice on every gate row) fails
  // itemData(a, b, t): the two are the same slot of two items of one list (a card's provenance line, a version's signer) and
  // another item of the list says something else there: each item's own data, which repeats when two items agree. A
  // sentence every item of the list says alike is a notice for the list, said once (the ownership line on every gate row)
  const ITEM = 'li, article, tr, [role=listitem], [role=row]';
  const slotOf = (e) => { const it = e.closest(ITEM); if (!it || !it.parentElement) return null; const path = []; for (let x = e; x && x !== it; x = x.parentElement) path.push(x.tagName + '.' + [...x.classList].sort().join('.')); return { it, list: it.parentElement, path: path.join('<') }; };
  const itemData = (a, b, t) => { const x = slotOf(a), y = slotOf(b); if (!x || !y || x.list !== y.list || x.it === y.it || x.path !== y.path) return false;
    return [...x.list.children].some((it) => { const e = [it, ...it.querySelectorAll('*')].find((z) => { const q = slotOf(z); return q && q.it === it && q.path === x.path; }); return e && !(e.innerText || '').replace(/\s+/g, ' ').includes(t); }); };
  { const said = new Map(); for (const root of scope) for (const b of root.querySelectorAll('p, li, dd, .callout, .more, .empty, [role=note], [role=status]')) {
      if (!vis(b) || b.closest('[aria-hidden="true"], [data-vqa-overlay], pre, code, .visually-hidden, [role=listbox], [role=menu]')) continue;
      if (b.querySelector('p, li, dd, .callout, .more')) continue; // the innermost block says it
      for (const sn of (b.innerText || '').split(/(?<=[.!?])\s+/)) { const t = sn.trim().replace(/\s+/g, ' '); if (t.split(' ').length < 5 || t.length < 28) continue; const was = said.get(t); if (was && was !== b && !was.contains(b) && !b.contains(was) && !itemData(was, b, t)) add('repeated-sentence', b, `said twice on the page: "${t.slice(0, 70)}"`); else said.set(t, b); } } }
  // 3) misalignment
  // label-offcentre (#600 M16 phase 13): a control's one-line label sits vertically centred in its border box (top and
  // bottom gaps within 1px), whatever element carries the button look: button, [role=button], a.btn and summary.btn. A
  // hand-rolled summary.btn kept its own display and sat off-centre; this is the check that catches the next one. A decorative
  // glyph (aria-hidden, the Create menu's ▾) is no label: its font's metrics differ by platform, the words' do not.
  const labelBox = (el) => { let t = Infinity, b = -Infinity; const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT); const rg = document.createRange(); for (let n = w.nextNode(); n; n = w.nextNode()) { if (!n.nodeValue.trim() || !vis(n.parentElement) || srOnly(n.parentElement) || n.parentElement.closest('[aria-hidden=true]')) continue; rg.selectNodeContents(n); for (const q of rg.getClientRects()) if (q.width > 0 && q.height > 0) { t = Math.min(t, q.top); b = Math.max(b, q.bottom); } } return t < b ? { t, b } : null; };
  // a font's glyph box sits off its line box by the font's own ascent and descent (DejaVu on Linux reads ~1.3px high where
  // the macOS fonts read 0): the offset a line of the same font shows centred in a flex box is the font's, never the
  // control's, so it is taken off before the 1px tolerance
  const biasCache = new Map();
  const fontBias = (el, st, h) => { const k = [st.fontFamily, st.fontSize, st.fontWeight, st.lineHeight, Math.round(h)].join('|'); if (biasCache.has(k)) return biasCache.get(k);
    const box = document.createElement('div'); box.setAttribute('data-vqa-overlay', ''); box.style.cssText = `position:absolute;left:-9999px;top:0;display:flex;align-items:center;height:${Math.round(h) + 20}px;font-family:${st.fontFamily};font-size:${st.fontSize};font-weight:${st.fontWeight};line-height:${st.lineHeight}`;
    const sp = document.createElement('span'); sp.textContent = 'Hxg'; box.append(sp); document.body.append(box);
    const rg = document.createRange(); rg.selectNodeContents(sp.firstChild); const q = rg.getBoundingClientRect(), b = box.getBoundingClientRect(); box.remove();
    const v = q.height ? (q.top - b.top) - (b.bottom - q.bottom) : 0; biasCache.set(k, v); return v; };
  for (const root of scope) for (const el of root.querySelectorAll('button, [role=button], a.btn, summary.btn')) {
    if (!vis(el) || srOnly(el) || el.closest('[data-vqa-overlay], svg, .metro')) continue; // a drawing's marks (the SVG models, Delivery's map) place their words on purpose
    const r = el.getBoundingClientRect(); if (r.height < 14 || r.height > 64 || r.width < 8) continue;
    const lb = labelBox(el); if (!lb) continue; const st = cs(el); const lh = parseFloat(st.lineHeight) || parseFloat(st.fontSize) * 1.3;
    if (lb.b - lb.t > lh * 1.6) continue; // a label that wraps is a row, not a control label
    const gt = lb.t - (r.top + parseFloat(st.borderTopWidth)), gb = r.bottom - parseFloat(st.borderBottomWidth) - lb.b;
    const off = gt - gb - fontBias(el, st, lb.b - lb.t);
    if (Math.abs(off) > 1) add('label-offcentre', el, `label off centre by ${off.toFixed(1)}px (top gap ${gt.toFixed(1)}, bottom gap ${gb.toFixed(1)})`);
  }
  for (const root of scope) for (const par of root.querySelectorAll('*')) {
    const kids = [...par.children].filter((k) => vis(k) && !/absolute|fixed/.test(cs(k).position)); if (kids.length < 2) continue;
    const ps = cs(par); const flexRow = /flex/.test(ps.display) && !/column/.test(ps.flexDirection);
    // buttons in one row with different heights
    const btns = kids.map((k) => (k.matches('.ovm') && k.querySelector(':scope > button')) || k).filter((k) => k.matches('button, a.btn, .btn, select, input:not([type=checkbox]):not([type=radio])') && !k.matches('.linkb')); // a text link drawn as a button (.linkb) has no box to match
    if (btns.length > 1) { const rows = new Map(); for (const k of btns) { const r = k.getBoundingClientRect(); const key = Math.round((r.top + r.height / 2) / 8); (rows.get(key) || rows.set(key, []).get(key)).push([k, r]); } for (const row of rows.values()) if (row.length > 1) { const hs = row.map((x) => x[1].height); const d = Math.max(...hs) - Math.min(...hs); if (d > 1 && d <= 8) add('btn-height', par, `buttons in a row differ by ${d.toFixed(1)}px (${hs.map((h) => h.toFixed(0)).join('/')})`); if (d <= 1 && flexRow) { const ms = row.map((x) => labelBox(x[0])).filter(Boolean).map((q) => (q.t + q.b) / 2); const m = ms.length > 1 ? Math.max(...ms) - Math.min(...ms) : 0; if (m > 1) add('btn-baseline', par, `button labels in a row sit ${m.toFixed(1)}px apart`); } } }
    // same-class siblings: top misaligned in a row, left misaligned in a column
    const byCls = new Map(); for (const k of kids) { const c = typeof k.className === 'string' ? k.className.trim() : ''; if (!c) continue; const key = k.tagName + '.' + c.split(/\s+/)[0]; (byCls.get(key) || byCls.set(key, []).get(key)).push(k); }
    for (const grp of byCls.values()) { if (grp.length < 2) continue; const rs = grp.map((k) => k.getBoundingClientRect());
      for (let i = 1; i < rs.length; i++) { const a = rs[i - 1], b = rs[i]; const dTop = Math.abs(a.top - b.top), dLeft = Math.abs(a.left - b.left);
        if (b.left > a.right - 2 && dTop > 1 && dTop <= 6 && flexRow && ps.alignItems !== 'baseline' && Math.abs(a.height - b.height) < 1) add('misalign-top', grp[i], `top differs by ${dTop.toFixed(1)}px from previous sibling`);
        if (b.top > a.bottom - 2 && dLeft > 1 && dLeft <= 6 && ps.textAlign !== 'center' && ps.alignItems !== 'center' && cs(grp[i]).display !== 'inline') add('misalign-left', grp[i], `left differs by ${dLeft.toFixed(1)}px from previous sibling`);
      }
      /* uneven heights are allowed when cards size to content; empty-bottom covers stretched cards */
    }
    // icon vs label vertical centring in flex rows
    if (flexRow && ps.alignItems !== 'baseline') { for (let i = 0; i < kids.length - 1; i++) { const a = kids[i], b = kids[i + 1]; const isIco = (k) => k.tagName === 'svg' || k.matches('i, .ico, .icon, img') && (k.getBoundingClientRect().width <= 24); if (isIco(a) !== isIco(b) && (a.textContent.trim() || b.textContent.trim())) { const ra = a.getBoundingClientRect(), rb = b.getBoundingClientRect(); if (ra.height > 40 || rb.height > 40) continue; const d = Math.abs((ra.top + ra.bottom) / 2 - (rb.top + rb.bottom) / 2); if (d > 1.5 && d <= 6) add('icon-center', par, `icon and label centres differ by ${d.toFixed(1)}px`); } } }
  }

  // 4) containers: card-like boxes (a visible border on all four sides)
  const accRGB = (() => { const t = document.createElement('i'); t.style.color = getComputedStyle(document.documentElement).getPropertyValue('--c-accent').trim(); document.body.append(t); const c = getComputedStyle(t).color; t.remove(); return c; })();
  const filled = (el) => getComputedStyle(el).backgroundColor === accRGB;
  const cardLike = (el) => { const st = cs(el); if (el.closest('svg') || st.display === 'inline' || st.display === 'contents') return false; const w = ['Top', 'Right', 'Bottom', 'Left'].map((k) => parseFloat(st['border' + k + 'Width']) > 0 && st['border' + k + 'Style'] !== 'none' && !/rgba\(.*,\s*0\)$/.test(st['border' + k + 'Color'])); return w.every(Boolean); };
  for (const root of scope) for (const card of root.querySelectorAll('*')) {
    if (!vis(card) || !cardLike(card) || srOnly(card)) continue; const cr = card.getBoundingClientRect(); if (cr.width < 40 || cr.height < 24) continue; const st = cs(card);
    if (card.matches('input, select, textarea, button, .btn, .dd-btn, .chip, .chipl, .tag, kbd, .pe-chip, .cell, .opt, .seg, .seg button, .fchip, .aggb, .st, .prov, .cpb, .apb, .icon-btn, .pill, .sq, .pn, .tki, .count, img')) continue;
    const bt = parseFloat(st.borderTopWidth), bb = parseFloat(st.borderBottomWidth), bl = parseFloat(st.borderLeftWidth), br = parseFloat(st.borderRightWidth);
    const clip = /hidden|clip|auto|scroll/.test(st.overflowX + st.overflowY);
    // a) nothing inside sits outside the border box or on a border line
    for (const a of atoms) { if (!card.contains(a.el) || a.el === card || a.svg) continue; { const ov = a.el.closest('[role=menu], .lbx-pop, .ovm-l, .dd-lb, [role=tooltip]'); if (ov && ov !== card && card.contains(ov) && /absolute|fixed/.test(cs(ov).position)) continue; } /* a popover the card holds floats above it */ { let fx = false; for (let e = a.el; e && e !== card; e = e.parentElement) if (cs(e).position === 'fixed') { fx = true; break; } if (fx) continue; } /* a control fixed to the viewport (full screen's zoom and exit) floats over the page, never inside the card that holds it in the DOM */ const r = a.r;
      if (!clip && (r.top < cr.top - 0.5 || r.left < cr.left - 1 || r.right > cr.right + 1 || r.bottom > cr.bottom + 1)) { if (!/absolute|fixed/.test(cs(a.el).position) || a.ctl) add('outside-card', a.el, `sticks out of ${desc(card)} by ${Math.round(Math.max(cr.top - r.top, cr.left - r.left, r.right - cr.right, r.bottom - cr.bottom))}px`); }
      else if (!a.ctl && !/auto|scroll/.test(st.overflowX + st.overflowY) && ((r.top < cr.top + bt && r.bottom > cr.top) || (r.bottom > cr.bottom - bb && r.top < cr.bottom) || (r.left < cr.left + bl && r.right > cr.left) || (r.right > cr.right - br && r.left < cr.right))) add('on-border', a.el, `text touches the border of ${desc(card)}`);
    }
    // b) empty bottom in a stretched card
    const par = card.parentElement; const ps = par ? cs(par) : null;
    // a pane that scrolls its own content (overflow auto or scroll) is a column of the layout, not a card sized to its content:
    // it runs the row's height by design so no column ends in a dead area beside a taller one (dead-column, maintainer
    // finding 2026-12-26, the builder's details panel beside its drawing), and the room under its content is where that
    // content grows and scrolls, never a hole in a card
    const pane = /auto|scroll/.test(st.overflowY);
    if (!pane && ps && (/grid|flex/.test(ps.display)) && !/column/.test(ps.flexDirection || '') && /stretch|normal/.test(st.alignSelf === 'auto' ? ps.alignItems : st.alignSelf)) {
      const kids = [...card.children].filter((k) => vis(k) && !/absolute|fixed/.test(cs(k).position)); if (kids.length) { const last = Math.max(...kids.map((k) => k.getBoundingClientRect().bottom)); const gap = cr.bottom - bb - parseFloat(st.paddingBottom) - last; if (gap > 48) add('empty-bottom', card, `${Math.round(gap)}px empty at the bottom of a stretched card`); } }
    // c) one alignment rule: controls and text in a card start at the content edge unless they share a line
    if (!card.closest('[role=toolbar], .bar, .ph, table, .pipe, .seg, .empty, .stn, .flow, .tiles') && st.textAlign !== 'center') {
      const cl = cr.left + bl + parseFloat(st.paddingLeft);
      for (const el of card.querySelectorAll('.btn, .ap, .actions, .ovd-a, .r')) { if (!vis(el) || el.closest('.dd, table, .pe-range, .pe-add, .seg, [role=toolbar], .bar, .stn, .tiles, .pipe') || /absolute|fixed/.test(cs(el).position)) continue; /* a control placed over the card (or fixed to the viewport) is not in its flow */ const nearestCard = (() => { for (let a = el.parentElement; a && a !== card; a = a.parentElement) if (cardLike(a)) return a; return card; })(); if (nearestCard !== card) continue;
        const r = el.getBoundingClientRect(); if (r.left - cl <= 24 || el.closest('#toast')) continue; let shared = false;
        for (let x = el; x && x !== card && !shared; x = x.parentElement) { const px = x.parentElement; if (!px) break; for (const sib of px.childNodes) { if (sib === x) break; const sr = sib.nodeType === 3 ? (() => { const rg = document.createRange(); rg.selectNodeContents(sib); return sib.data.trim() ? rg.getBoundingClientRect() : null; })() : sib.nodeType === 1 && vis(sib) ? sib.getBoundingClientRect() : null; if (sr && sr.width && Math.min(sr.bottom, r.bottom) - Math.max(sr.top, r.top) > 2 && sr.right <= r.left + 2) { shared = true; break; } } if (cs(px).textAlign === 'center' || cs(px).justifyContent === 'center') shared = true; }
        if (!shared) { let above = null; for (const t of card.querySelectorAll('p, a, b, span, h2, h3, h4, li, dd, dt')) { if (t.contains(el) || el.contains(t) || !vis(t) || !t.textContent.trim()) continue; const tr = t.getBoundingClientRect(); if (tr.bottom <= r.top + 2 && tr.bottom > r.top - 80 && (!above || tr.bottom > above.bottom || (tr.bottom === above.bottom && tr.left < above.left))) above = tr; } if (above && Math.abs(r.left - above.left) <= 24) shared = true; }
        if (!shared) add('zigzag', el, `starts ${Math.round(r.left - cl)}px right of the content edge of ${desc(card)}`); }
    }
  }
  for (const lg of document.querySelectorAll('fieldset > legend')) { const fs = lg.parentElement; if (!vis(lg) || srOnly(lg) || lg.classList.contains('visually-hidden')) continue; if (cs(lg).float === 'none' && parseFloat(cs(fs).borderTopWidth) > 0 && cs(fs).borderTopStyle !== 'none') add('legend-on-border', lg, 'legend drawn on the fieldset border'); }
  // 6) a sideways scroller that cuts text at its edge needs a visible cue (fade or scrollbar room)
  for (const el of document.querySelectorAll('*')) { const st = cs(el); if (!/auto|scroll/.test(st.overflowX) || el.scrollWidth <= el.clientWidth + 1 || !vis(el) || el.matches('pre, textarea, .code, canvas') || el.closest('pre')) continue; if ((st.maskImage || st.webkitMaskImage || 'none') === 'none' && el.offsetHeight - el.clientHeight < 4) add('scroll-cut', el, 'content cut at the edge of a sideways scroller with no cue'); }
  // 7) HARD: zero horizontal scroll. Any visible element whose x-axis scrolls (overflow-x auto/scroll and scrollWidth > clientWidth) fails, pre and tables included
  for (const el of document.querySelectorAll('*')) { const st = cs(el); if (!/auto|scroll/.test(st.overflowX) || el.scrollWidth <= el.clientWidth + 1 || !vis(el) || el === de || el === document.body) continue; add('xscroll', el, `scrolls sideways ${el.scrollWidth} > ${el.clientWidth}`); }
  if (document.body.scrollWidth > vw + 1) add('hscroll', document.body, `body scrollWidth ${document.body.scrollWidth} > ${vw}`);
  // 5) equal options look equal: one filled button among same-class siblings (cards that each carry an action button; a bare
  // toggle such as a revision's A/B pick or the isometric zoom is no action). The top of a queue (Home's .mq-top, Delivery's
  // To decide .mq-top) carries the one primary: the next thing to do
  for (const root of scope) for (const par of root.querySelectorAll('*')) { const kids = [...par.children].filter((k) => vis(k) && typeof k.className === 'string' && k.className && (k.matches('article, li') || /card|tile|blk|start|opt/.test(k.className))); if (kids.length < 2) continue; const groups = new Map(); for (const k of kids) { const c = k.className.trim().split(/\s+/).filter((x) => !/^(err|warn|ok|muted|on|cur|done|unk|info|hrel|rel)$/.test(x)).sort().join('.'); (groups.get(c) || groups.set(c, []).get(c)).push(k); }
    for (const [c, g] of groups) { if (g.length < 2 || !g.every((k) => k.querySelector('.btn'))) continue; const f = g.filter((k) => [...k.querySelectorAll('.btn, button')].some((b) => vis(b) && filled(b))); if (f.length === 1 && !f[0].matches('.mq-top')) add('primary-among-equals', f[0], `the only filled action among ${g.length} .${c}`); } }
  // 9) code blocks (maintainer rule): never narrower than 20ch, and a YAML key is never broken mid-token
  for (const el of document.querySelectorAll('pre.code, pre.codeview, .cv-hl, .fc-src, #cv-src')) {
    if (!(el.checkVisibility ? el.checkVisibility() : el.getClientRects().length) || el.closest('[hidden]')) continue; const s2 = getComputedStyle(el);
    const ctx = (window.__vqaC ||= document.createElement('canvas').getContext('2d')); ctx.font = `${s2.fontWeight} ${s2.fontSize} ${s2.fontFamily}`; const ch = ctx.measureText('0').width || 7;
    const w = el.clientWidth - parseFloat(s2.paddingLeft) - parseFloat(s2.paddingRight); if (w > 0 && w < 20 * ch) add('code-narrow', el, `code line box ${Math.round(w)}px < 20ch (${Math.round(20 * ch)}px)`);
    for (const k of el.querySelectorAll('.yk')) if (k.getClientRects().length > 1 && k.textContent.length * ch < w * 0.6) add('code-wrap', k, 'YAML key broken across lines'); // a key longer than the whole line has to wrap
    if (/anywhere|break-all/.test(s2.wordBreak + s2.overflowWrap) && s2.wordBreak === 'break-all') add('code-wrap', el, 'code breaks words per character (word-break: break-all)');
  }
  // off-center-label: a single-line label inside a boxed button sits in the middle of its content box (±2px both ways)
  for (const root of scope) for (const bt of root.querySelectorAll('button, a.btn, summary.btn, [role=button]')) { if (!bt.checkVisibility() || bt.closest('svg, [data-vqa-overlay]')) continue; const st = getComputedStyle(bt); const r = bt.getBoundingClientRect(); if (r.height >= 48 || r.width < 12) continue;
    const boxed = (parseFloat(st.borderTopWidth) > 0 && st.borderTopStyle !== 'none') || !/rgba\(0, 0, 0, 0\)|transparent/.test(st.backgroundColor); if (!boxed) continue;
    const centred = /flex/.test(st.display) ? /center/.test(st.justifyContent) : /grid/.test(st.display) ? /center/.test(st.justifyContent + st.justifyItems) || st.textAlign === 'center' : st.textAlign === 'center'; if (!centred) continue;
    if (['::before', '::after'].some((ps) => { const p = getComputedStyle(bt, ps); return p.content !== 'none' && p.content !== 'normal' && !/absolute|fixed/.test(p.position) && p.display !== 'none'; })) continue; // an in-flow dot or caret pseudo is part of the label row
    const rg = document.createRange(); rg.selectNodeContents(bt); const q = [...rg.getClientRects()].filter((x) => x.width > 0.5 && x.height > 0.5); if (!q.length) continue;
    const tl = Math.min(...q.map((x) => x.left)), tr = Math.max(...q.map((x) => x.right)), tt = Math.min(...q.map((x) => x.top)), tb = Math.max(...q.map((x) => x.bottom)); if (tb - tt > 26 || tr - tl > r.width) continue;
    const L = r.left + parseFloat(st.borderLeftWidth) + parseFloat(st.paddingLeft), R = r.right - parseFloat(st.borderRightWidth) - parseFloat(st.paddingRight), T = r.top + parseFloat(st.borderTopWidth) + parseFloat(st.paddingTop), B = r.bottom - parseFloat(st.borderBottomWidth) - parseFloat(st.paddingBottom);
    const dx = (tl + tr) / 2 - (L + R) / 2, dy = (tt + tb) / 2 - (T + B) / 2; if (Math.abs(dx) > 2 || Math.abs(dy) > 2) add('off-center-label', bt, `label off centre by ${dx.toFixed(1)}px x, ${dy.toFixed(1)}px y`); }
  // duplicate-action: the same action (same target: href or data-* action attributes) rendered twice on the page, e.g. the header
  // "{ } Code" and the rail "{ } Code". label-inconsistency: one action shown with different labels on the same page.
  // A page's primary that is the first row of its own to-do list (a service's Fix, its Review the decision beside the row's
  // Review) is that row's action raised, not a second one, and it may name it in full.
  { const ACT = window.__actions(scope); const byT = new Map(); for (const a of ACT) if (a.target) (byT.get(a.target) || byT.set(a.target, []).get(a.target)).push(a);
    for (const [t, L] of byT) { if (L.length > 1 && !L.every((a) => a.list || a.el.matches('.ph-actions .btn.primary'))) add('duplicate-action', L[1].el, `"${L[1].label}" duplicates "${L[0].label}" on the same page (${t})`);
      const labels = [...new Set(L.map((a) => a.label))]; if (labels.length > 1 && !L.every((a) => a.list || a.el.matches('.ph-actions .btn.primary'))) add('label-inconsistency', L[0].el, `one action, ${labels.length} labels: ${labels.map((x) => `"${x}"`).join(' vs ')}`); } }
  // mobile-only / desktop-only controls: a sheet's Close (outside any dialog) or a full-width short button at desktop; key hints at phone width
  { const desk = innerWidth >= 1024;
    for (const root of scope) for (const el of root.querySelectorAll('button, a.btn, [role=button]')) { if (!el.checkVisibility() || el.closest('[role=dialog], .dlg, .drawer, .lbx-pop, .ovm-l, [role=menu], [role=listbox], #toast, .spal, [data-vqa-overlay]')) continue;
      const tx = (el.textContent || '').trim(); const r = el.getBoundingClientRect(); const pr = el.parentElement.getBoundingClientRect();
      if (desk && /^(Close|Done|Hide)$/i.test(tx) && el.closest('aside, .rail, .sheet, [class*=sheet], [class*=rail]')) add('mobile-only-at-desktop', el, `a sheet "${tx}" control is shown at ${innerWidth}px, where the panel is not a sheet`);
      else if (desk && tx.length <= 24 && r.width > 320 && r.width > pr.width * 0.9 && !el.closest('form, fieldset, .fld')) add('mobile-only-at-desktop', el, `a ${Math.round(r.width)}px full-width "${tx}" button at ${innerWidth}px (a phone layout leaking to desktop)`); }
    if (innerWidth < 700) for (const root of scope) for (const el of root.querySelectorAll('kbd')) if (el.checkVisibility() && !el.closest('[role=dialog] .keys, #dlg-root .keys, .dlg [data-keys]')) add('desktop-only-on-mobile', el, `keyboard hint "${el.textContent.trim()}" shown at ${innerWidth}px`); }
  // grid-misalignment: cards side by side in one row: titles, meta lines and action rows line up (±4px) and the cards are equally tall
  for (const root of scope) for (const par of root.querySelectorAll('*')) { const ps = getComputedStyle(par); if (!/grid|flex/.test(ps.display) || /column/.test(ps.flexDirection)) continue;
    const kids = [...par.children].filter((k) => k.checkVisibility() && !/absolute|fixed/.test(getComputedStyle(k).position) && (k.matches('article, li, section') || /card|tile/.test(typeof k.className === 'string' ? k.className : ''))); if (kids.length < 2) continue;
    const rows = new Map(); for (const k of kids) { const r = k.getBoundingClientRect(); if (r.width < 80 || r.height < 40) continue; const kind = k.tagName + '.' + (typeof k.className === 'string' ? k.className.trim().split(/\s+/).filter((c) => !/^(on|cur|sel|active|err|warn|ok|muted|unk|info|done)$/.test(c)).sort().join('.') : ''); const key = kind + '|' + Math.round(r.top / 4); (rows.get(key) || rows.set(key, []).get(key)).push([k, r]); } /* only cards of the same kind (class signature) are compared */
    for (const row of rows.values()) { if (row.length < 2) continue; const hs = row.map(([, r]) => r.height); if (Math.max(...hs) - Math.min(...hs) > 4 && /stretch|normal/.test(ps.alignItems)) add('grid-misalignment', par, `cards in one row differ in height by ${Math.round(Math.max(...hs) - Math.min(...hs))}px`);
      const part = (k, sel) => { const e = k.querySelector(sel); return e && e.checkVisibility() ? e.getBoundingClientRect().top - k.getBoundingClientRect().top : null; };
      for (const [name, sel] of [['titles', 'h2, h3, h4, b, strong'], ['action rows', ':scope > .actions, :scope > .cf-card-a, :scope > .card-a, :scope > footer']]) { const v = row.map(([k]) => part(k, sel)).filter((x) => x !== null); if (v.length >= 2 && Math.max(...v) - Math.min(...v) > 4) add('grid-misalignment', par, `${name} of side-by-side cards are ${Math.round(Math.max(...v) - Math.min(...v))}px out of line`); } } }
  // vague-button-label: a button that says only a verb and a pronoun ("Use it", "Open it", "Create one in Pacto") or a bare generic
  // ("Go", "Submit", "Continue", "OK"); allowed in a confirm dialog or a to-do row whose title states the action
  { const VAGUE = /^(use|open|create|add|start|do|try|get|run|apply|see|view|show|go|submit|continue|proceed|ok|okay|yes|confirm)( (it|this|that|one|them|here|now))?( in pacto)?[.!…]?$/i;
    for (const root of scope) for (const el of root.querySelectorAll('button, a.btn, [role=button], input[type=submit], input[type=button]')) { if (!el.checkVisibility() || el.closest('svg, [data-vqa-overlay]')) continue;
      const t = (el.value || el.textContent || '').replace(/\s+/g, ' ').trim(); if (!VAGUE.test(t)) continue;
      const dlg = el.closest('[role=dialog], [role=alertdialog], .dlg'); const title = dlg?.querySelector('h1, h2, h3, [id$="-h"], .dlg-h')?.textContent.trim() || dlg?.getAttribute('aria-label') || '';
      if (dlg && /^(confirm|ok|okay|yes|continue|proceed)$/i.test(t) && title.split(/\s+/).length >= 2) continue;
      // a row of a to-do list whose title states the action ("Confirm the new environment staging" beside Confirm)
      const row = el.closest('li'); const rt = row?.querySelector('a, .t1')?.textContent.replace(/\s+/g, ' ').trim() || ''; if (row && /^(confirm|ok|okay|yes|continue|proceed)$/i.test(t) && new RegExp('^\\W*' + t + ' \\S+ \\S+', 'i').test(rt)) continue;
      add('vague-button-label', el, `button says only "${t}"; name what it does (e.g. "Use postgresql", "Create the offering")`); } }
  // jargon-outside-advanced: platform jargon in the create flow and the offering/claim pages only inside an Advanced disclosure or
  // with an inline explanation (.term, abbr[title], dfn, a glossary link); on other pages report-only. Text a block's owner
  // wrote (its summary, [data-owner-text]) is the owner's words, never product copy
  { const JARGON = /(?<![\w.-])(Compositions?|XRDs?|providers?|functions?|schemas?|digests?|claims?|render(?:s|ed|ing)?|tiers?|bindings?)(?![\w-])/i; // a word, not part of a name like invoices-claim
    const strict = /^#\/(build\/new|offerings\/[^/?]+(\/create)?)/.test(location.hash); const seenJ = new Set();
    for (const root of scope) { const tw = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (JARGON.test(n.data) ? 1 : 2) });
      for (let n; (n = tw.nextNode());) { const pe = n.parentElement; if (!pe || pe.closest('script, style, pre, code, kbd, textarea, input, select, option, .code, [data-vqa-overlay], [hidden], .visually-hidden, #dlg-root .codeview, .cv-hl, .yk, [aria-hidden=true]') || !pe.checkVisibility()) continue;
        if (pe.closest('.term, abbr[title], dfn, [title], a[href*="glossary"], [data-gloss], [data-owner-text]')) continue;
        const det = pe.closest('details'); if (det && /advanced/i.test(det.querySelector(':scope > summary')?.textContent || '')) continue;
        const nx = pe.nextElementSibling; if (nx && nx.matches('.term, abbr[title], dfn, a[href*="glossary"], [data-gloss]')) continue;
        const m = n.data.match(JARGON)[0]; const k = m.toLowerCase().replace(/s$/, '') + '|' + (pe.closest('section, .card, .cf, main')?.className || ''); if (seenJ.has(k)) continue; seenJ.add(k);
        add(strict ? 'jargon-outside-advanced' : 'jargon-outside-advanced-report', pe, `"${m}" in "${n.data.trim().slice(0, 60)}" outside an Advanced section and without an explanation`); } } }
  // copy: banned words and the serial (Oxford) comma in visible text; "building block" only in the glossary
  { const seen = new Set(); const glossary = /^#\/glossary/.test(location.hash); const blocks = new Set();
    for (const root of scope) { const tw = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (n.data.trim() ? 1 : 2) });
      for (let n; (n = tw.nextNode());) { let c = n.parentElement; if (!c || c.closest('script,style,noscript,template,[hidden],[data-vqa-overlay],pre,code,textarea,.code')) continue; while (c.parentElement && c !== root && /^(inline|contents)/.test(getComputedStyle(c).display)) c = c.parentElement; if (c.checkVisibility()) blocks.add(c); } }
    const RULES = [[/\bbuilding[ -]blocks?\b/i, 'says "building block" (name the kind)', () => glossary], [/\bblockchains?\b/i, 'says "blockchain"'], [/\brungs?\b/i, 'says "rung" (say step or environment)'],
      [/\b[A-Za-z][\w'’-]*(?: [\w'’-]+){0,2}, (?![\w-]+(?:ed|ing)\b)[\w'’-]+(?: [\w'’-]+){0,2}, (?:and|or) [\w'’]/, 'serial (Oxford) comma']];
    // cost figures: Pacto's only cost source is OpenCost; an amount must say so and how fresh it is (same element or its container),
    // and a cloud-managed resource's cost must read Unknown while the page says cloud costs are not connected
    // an amount: a symbol, an ISO 4217 code before or after the number (the viewer's locale decides), or a per-month price
    const CUR = Intl.supportedValuesOf('currency').join('|'); const MCODE = new RegExp(`\\b(?:${CUR})[ \\u00a0]?\\d[\\d.,]*|\\b\\d[\\d.,]*[ \\u00a0]?(?:${CUR})(?![\\w-])`); // same line only; CVE-2026 is an advisory, not Cape Verdean escudos
    const MSYM = /(?:[€£¥₹]|\bUS\$|(?<![\w{])\$)[\s\u00a0]?\d[\d.,]*|\d[\d.,]*[\s\u00a0]?[€£¥₹]/; // a currency symbol: never in cost rendering (Amendment 2026-11-29 of 600: the source's code, never a symbol)
    const MPER = /\b\d[\d.,]*\s*(?:\/\s*mo(?:nth)?\b|per month)/i;
    const MONEY = { test: (t) => MSYM.test(t) || MCODE.test(t) || MPER.test(t) }; const mOf = (t) => t.match(MSYM) || t.match(MCODE) || t.match(MPER);
    const cloudOff = /cloud costs? (?:are|is) not connected|cloud costs? (?:aren.t|isn.t) connected|no cloud cost/i.test(document.body.innerText);
    for (const c of blocks) { const t = c.innerText || ''; const mm = mOf(t); if (mm) { if (MSYM.test(mm[0])) add('copy', c, `cost figure "${mm[0]}" with a hard-coded currency symbol (format with the source's ISO 4217 code and the viewer's locale)`); const pt = c.parentElement?.innerText || ''; /* the element or a small immediate container */ const ctx = t + ' ' + (pt.length < 300 ? pt : ''); const k = 'cost|' + mm[0] + '|' + t.slice(0, 40); if (!seen.has(k)) { seen.add(k);
        if (!(/OpenCost/i.test(ctx) && /\bas of\b/i.test(ctx))) add('copy', c, `cost figure "${mm[0]}" without its source and freshness (say "from OpenCost, as of …")`);
        else if (cloudOff && /\b(RDS|S3|GCS|ElastiCache|SQS|Cloud SQL|Azure|bucket|cloud-managed|managed (?:database|service))\b/i.test(ctx)) add('copy', c, `cost figure "${mm[0]}" for a cloud-managed resource while the page says cloud costs are not connected (it should read Unknown)`); } }
      for (const [re, msg, skip] of RULES) { if (skip && skip()) continue; const m = t.match(re); if (!m) continue; const k = msg + '|' + m[0]; if (seen.has(k)) continue; seen.add(k); add('copy', c, `${msg}: "${t.slice(Math.max(0, m.index - 20), m.index + m[0].length + 10).replace(/\s+/g, ' ')}"`); } } }
  // R14-33: words never run together across an inline element ('the /statusendpoint', 'and1 more', two buttons with no
  // gap): the text before or after an inline child needs a space unless the parent lays its children out with a gap (flex, grid)
  for (const root of scope) for (const el of root.querySelectorAll('span, a, b, strong, em, code, bdi, kbd, button')) { if (!el.checkVisibility() || el.closest('[aria-hidden=true], [data-vqa-overlay], svg, pre, .visually-hidden')) continue;
    const ps = el.parentElement && getComputedStyle(el.parentElement).display; if (!ps || /flex|grid|table/.test(ps) || !/inline/.test(getComputedStyle(el).display)) continue;
    const t = (el.textContent || ''); if (!t.trim()) continue;
    const pv = el.previousSibling, nx = el.nextSibling, pt = pv && (pv.nodeType === 3 ? pv.textContent : pv.nodeType === 1 && /inline/.test(getComputedStyle(pv).display) ? pv.textContent : '') || '', nt = nx && (nx.nodeType === 3 ? nx.textContent : nx.nodeType === 1 && /inline/.test(getComputedStyle(nx).display) ? nx.textContent : '') || '';
    if ((/[\p{L}\p{N}]$/u.test(pt) && /^[\p{L}\p{N}]/u.test(t)) || (/[\p{L}\p{N}]$/u.test(t) && /^[\p{L}\p{N}]/u.test(nt))) add('copy', el, `words run together around "${t.trim().slice(0, 30)}": "${(pt.slice(-12) + t + nt.slice(0, 12)).replace(/\s+/g, ' ')}"`); }
  // no-name: a visible button, link or [role=button] with no text and no accessible name (icon-only)
  for (const root of scope) for (const el of root.querySelectorAll('button, a[href], [role=button], [role=tab], [role=menuitem], [role=option], summary')) { if (!el.checkVisibility() || el.closest('[aria-hidden=true], [data-vqa-overlay]')) continue;
    // the name in the accessible-name order (aria-labelledby, aria-label, the content, title): a glyph's aria-label ("Zoom in"
    // on "+") names it, and only a name that is itself a bare glyph is none
    const lb = el.getAttribute('aria-labelledby'); const named = (lb && lb.split(/\s+/).map((id) => document.getElementById(id)?.textContent.trim() || '').join(' ').trim()) || (el.getAttribute('aria-label') || '').trim() || (el.textContent || '').trim() || [...el.querySelectorAll('img[alt], svg title, svg[aria-label]')].map((x) => (x.getAttribute('alt') || x.getAttribute('aria-label') || x.textContent).trim()).find(Boolean) || (el.getAttribute('title') || '').trim();
    if (!named || /^[^\p{L}\p{N}]{1,3}$/u.test(String(named).trim())) add('no-name', el, 'icon-only control without an accessible name'); }
  // R14-14 (RC96): one name from the words shown. A control nested in another (an anchor inside a button reads as a link
  // in a button), an aria-label that leaves out a word the control shows (label in name), and a visually hidden twin of an
  // element's title that differs from it (the Code view's command with its spacing squashed and its digest shortened)
  for (const root of scope) for (const el of root.querySelectorAll('button, a[href], [role=button]')) { if (!el.checkVisibility() || el.closest('[aria-hidden=true], [data-vqa-overlay]')) continue;
    const inner = el.querySelector('button, a[href], [role=button]'); if (inner && inner.checkVisibility()) add('no-name', el, `a ${inner.tagName.toLowerCase()} nested inside a ${el.tagName.toLowerCase()}: "${(inner.textContent || '').trim().slice(0, 40)}"`);
    const al = (el.getAttribute('aria-label') || '').toLowerCase(); if (!al) continue;
    const seen = [...el.childNodes].map((n) => (n.nodeType === 3 ? n.textContent : n.nodeType === 1 && n.tagName !== 'svg' && !n.closest('[aria-hidden=true]') && !n.classList.contains('visually-hidden') ? n.textContent : '')).join(' ');
    const lost = (seen.toLowerCase().match(/\p{L}{3,}/gu) || []).filter((w) => !al.includes(w)); if (lost.length) add('no-name', el, `an accessible name "${al.slice(0, 50)}" that leaves out the shown "${lost.slice(0, 3).join(' ')}"`); }
  for (const root of scope) for (const h of root.querySelectorAll('[title] > .visually-hidden')) { const t = h.parentElement.getAttribute('title').trim(), v = (h.textContent || '').replace(/^[\s·]+/, '').trim();
    if (v && t && v !== t && (t.includes(v.slice(0, 12)) || v.includes(t.slice(0, 12)))) add('no-name', h.parentElement, `a visually hidden copy "${v.slice(0, 40)}" that differs from the title "${t.slice(0, 40)}"`); }
  // R13-37 (RC96): every form control has exactly one accessible name. A field, a combobox, a listbox, a radio or a checkbox
  // is named by its label, aria-label, aria-labelledby or title (a placeholder is no name); one <label> never wraps two
  // controls (a "Expires" label that also names the Persistent radio); and a name never runs two strings together
  // ("ShowingFind a team"). accessible-names.test.ts holds the same rules statically over every component.
  for (const root of scope) for (const el of root.querySelectorAll('input:not([type=hidden]):not([type=submit]):not([type=button]), select, textarea, [role=combobox], [role=listbox], [role=radio], [role=checkbox], [role=switch], [role=slider]')) {
    if (!el.checkVisibility() || el.closest('[aria-hidden=true], [data-vqa-overlay]') || el.classList.contains('dd-native')) continue;
    const lb = el.getAttribute('aria-labelledby'); /* a label's text as it renders, as the accessible name reads it: its block and grid parts are separate words ("Namespace" over its hint reads "Namespace Empty takes…"), its inline parts run on ("ShowingFind a team") */ const lbl = el.labels ? [...el.labels].map((l) => l.innerText.replace(/\s+/g, ' ').trim()).filter(Boolean) : [];
    const nm = (el.getAttribute('aria-label') || '').trim() || (lb ? lb.split(/\s+/).map((id) => document.getElementById(id)?.textContent.trim() || '').join(' ').trim() : '') || lbl.join(' ') || (el.getAttribute('title') || '').trim();
    if (!nm) add('no-name', el, `a ${el.getAttribute('role') || el.tagName.toLowerCase()} with no accessible name (a placeholder is no name)`);
    else if (/[a-z][A-Z][a-z]/.test(nm) && !/(?:GitHub|GitLab|OpenCost|PagerDuty|JavaScript|TypeScript|PostgreSQL|MySQL|MongoDB|OpenTelemetry|CloudNativePG|OpenVEX|CycloneDX|iPhone)/.test(nm)) add('no-name', el, `an accessible name that runs two strings together: "${nm.slice(0, 60)}"`); }
  for (const root of scope) for (const l of root.querySelectorAll('label')) { if (!l.checkVisibility() || l.closest('[aria-hidden=true], [data-vqa-overlay]')) continue;
    const n = [...l.querySelectorAll('input:not([type=hidden]), select:not(.dd-native), textarea')].filter((x) => x.checkVisibility()).length; if (n > 1) add('no-name', l, `one label names ${n} controls: "${l.textContent.trim().replace(/\s+/g, ' ').slice(0, 50)}"`); }
  // aria-ref (unified audit round 1, U05 and U46): aria-describedby and aria-labelledby name only ids on the page, and an open
  // menu button (aria-haspopup=menu, aria-expanded=true) controls a role=menu whose actions are menuitems
  for (const root of scope) { for (const el of root.querySelectorAll('[aria-describedby], [aria-labelledby]')) { if (!el.checkVisibility() || el.closest('[aria-hidden=true], [data-vqa-overlay]')) continue;
      for (const a of ['aria-describedby', 'aria-labelledby']) for (const id of (el.getAttribute(a) || '').split(/\s+/).filter(Boolean)) if (!document.getElementById(id)) add('aria-ref', el, `${a} names #${id}, which is not on the page`); }
    for (const b of root.querySelectorAll('[aria-haspopup=menu][aria-expanded=true]')) { const l = document.getElementById(b.getAttribute('aria-controls') || '') || b.nextElementSibling;
      if (!l || l.getAttribute('role') !== 'menu') add('aria-ref', b, 'an open menu button controls no role=menu');
      else if ([...l.querySelectorAll('button, a[href]')].some((x) => x.checkVisibility() && x.getAttribute('role') !== 'menuitem')) add('aria-ref', b, 'an open menu holds an action that is no menuitem'); } }
  // code-btn (unified audit round 1, U35, RC31): a page that shows generated declarations (a YAML fold or a Code view on the
  // page itself, not in a dialog) carries the Code button in its page header, as every other such page does
  { const v = document.querySelector('main .view.on') || document.querySelector('#app');
    const yaml = v && [...v.querySelectorAll('details > summary, pre.code, [data-cf-yaml]')].find((x) => !x.closest('[role=dialog], .drawer, #dlg-root') && (x.tagName !== 'SUMMARY' || /\bYAML\b/.test(x.textContent || '')));
    if (yaml && !v.querySelector('.ph .code-btn, .ph-actions .code-btn')) add('code-btn', yaml, 'the page shows generated declarations but its header has no Code button'); }
  // state-mix (U47, RC41): a control that is the current choice never draws as disabled (greyed): selected and disabled
  // are distinct states
  for (const root of scope) for (const el of root.querySelectorAll('button:is([aria-pressed=true],[aria-checked=true],[aria-current]):not([aria-current=false])')) { if (!el.checkVisibility()) continue;
    if (parseFloat(getComputedStyle(el).opacity) < 0.9) add('state-mix', el, 'the current choice draws greyed like a disabled control'); }
  // empty-error: an empty state never reads or looks like an error, and an error ([role=alert]) never reads like an empty list
  for (const root of scope) { for (const el of root.querySelectorAll('.empty, [class*="-empty"], [class*="empty-"]')) { if (!el.checkVisibility()) continue; const t = (el.innerText || '').trim();
      if (el.closest('[role=alert]') || /\b(failed|error|couldn.t|could not|unreachable|denied)\b/i.test(t)) add('empty-error', el, `empty state reads like an error: "${t.slice(0, 60)}"`); }
    for (const el of root.querySelectorAll('[role=alert]')) { if (!el.checkVisibility()) continue; const t = (el.innerText || '').trim(); if (t && /^(no |nothing|none yet|empty)/i.test(t) && !/\b(failed|error|couldn.t|could not|unreachable|denied|refused)\b/i.test(t)) add('empty-error', el, `alert announces an empty state: "${t.slice(0, 60)}"`); } }
  // degenerate-labels: within one group (a list, a fieldset of checkboxes or radios, a select), >=3 siblings that read the same, or a choice labelled by one character, means the label lost its data (e.g. a name indexed as a string: 22 tools all read "p"). Digits are real values (1, 2, 3 replicas) and stay allowed.
  if (!window.__vqaLongOn) { const hid = (e) => !!e.closest('[aria-hidden=true], [role=presentation], [role=none]'); /* skipped in long mode: every name is swapped for one long value there; decorative items (aria-hidden, presentation) are not labels */
    const txt = (e) => (e.innerText || e.textContent || '').replace(/\s+/g, ' ').trim();
    // an item read by its name: its own aria-label, or the one control it holds (a run strip's ✓ links each name their run)
    const named = (e) => (e.getAttribute('aria-label') || (e.children.length === 1 ? e.children[0].getAttribute('aria-label') : '') || '').trim();
    const groups = new Map(); const CHOICE = new Set(); const put = (g, el, t, choice) => { if (hid(el)) return; if (!groups.has(g)) groups.set(g, []); groups.get(g).push([el, t]); if (choice) CHOICE.add(g); };
    for (const sl of document.querySelectorAll('select')) { const shown = sl.checkVisibility() || (sl.classList.contains('dd-native') && sl.nextElementSibling?.checkVisibility?.()); if (!shown) continue; for (const o of sl.options) put(sl, sl, (o.textContent || '').replace(/\s+/g, ' ').trim(), true); }
    for (const inp of document.querySelectorAll('input[type=checkbox], input[type=radio]')) { const lab = inp.closest('label') || (inp.id && document.querySelector(`label[for="${CSS.escape(inp.id)}"]`)); if (!lab || !lab.checkVisibility()) continue; const g = inp.closest('fieldset, [role=group], [role=radiogroup], ul, ol') || lab.parentElement; put(g, lab, txt(lab), true); }
    for (const ul of document.querySelectorAll('ul, ol, [role=listbox]:not([hidden])')) { if (!ul.checkVisibility() || ul.closest('svg, [data-vqa-overlay]')) continue; for (const li of ul.children) if ((li.tagName === 'LI' || li.getAttribute('role') === 'option') && li.checkVisibility() && !li.querySelector('input[type=checkbox], input[type=radio]')) put(ul, li, named(li) || txt(li)); }
    for (const [g, items] of groups) { const by = new Map(); for (const [el, t] of items) { if (!t) continue; by.set(t, (by.get(t) || 0) + 1); }
      const anchor = g.nodeType === 1 ? g : items[0][0];
      for (const [t, n] of by) if (n >= 3) add('degenerate-labels', anchor, `${n} items all read '${t.slice(0, 40)}'`);
      const shortL = !CHOICE.has(g) ? [] : items.filter(([, t]) => t.length === 1 && !/^\d$/.test(t)); if (shortL.length) add('degenerate-labels', anchor, `${shortL.length} choice label(s) of one character: '${[...new Set(shortL.map(([, t]) => t))].join("', '")}'`); } }
  // Ported from the retired layoutGate.ts (#600 M12, SPEC 22 r2 and 23), the rules this suite lacked:
  // squeezed: a word of 4+ characters broken down to under 3 characters per line (a column squeezed to a sliver);
  // lone-surrogate: half an emoji, cut by a truncation that counts UTF-16 units instead of characters.
  { let lone = null; const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const pe = n.parentElement, t = n.textContent || ''; if (!pe || !t.trim() || pe.closest('script, style, noscript, template, textarea, [aria-hidden=true], [data-vqa-overlay]') || !vis(pe) || srOnly(pe)) continue;
      if (!lone && /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/.test(t)) lone = pe;
      // maintainer finding 2026-12-23 (a to do row's title 'b / i / l…'): a text that runs over more than two lines at under
      // 8 characters a line, or an ordinary word (4 to 24 letters, no URL, path or hash) broken inside itself, is a column
      // squeezed by what sits beside it
      const all = document.createRange(); all.selectNodeContents(n); const tops = new Set([...all.getClientRects()].filter((r) => r.width > 0.5).map((r) => Math.round(r.top))).size;
      if (tops < 2) continue;
      if (tops > 2 && t.trim().length / tops < 8) { add('squeezed', pe, `${tops} lines for ${t.trim().length} characters`); continue; }
      let best = { at: 0, len: 0 }; for (const m of t.matchAll(/\S+/g)) if (m[0].length > best.len) best = { at: m.index, len: m[0].length };
      if (best.len >= 4) { const wr = document.createRange(); wr.setStart(n, best.at); wr.setEnd(n, best.at + best.len); const rs = [...wr.getClientRects()].filter((r) => r.width > 0.5);
        const lines = new Set(rs.map((r) => Math.round(r.top))).size; if (lines > 1 && best.len / lines < 3) { add('squeezed', pe, `${lines} lines for a ${best.len}-character word`); continue; } }
      if (!pe.closest('pre, code, kbd, .mono, .code, [data-vqa-token]')) for (const m of t.matchAll(/[A-Za-z]{4,24}/g)) {
        const w = m[0], around = t.slice(Math.max(0, m.index - 1), m.index + w.length + 1); if (/[/:@#=_]|\d/.test(around)) continue;
        const r2 = document.createRange(); r2.setStart(n, m.index); r2.setEnd(n, m.index + w.length);
        if (new Set([...r2.getClientRects()].filter((r) => r.width > 0.5).map((r) => Math.round(r.top))).size > 1) { add('squeezed', pe, `the word '${w}' breaks inside itself`); break; } } }
    if (lone) add('lone-surrogate', lone, 'a lone surrogate (a cut emoji)'); }
  // label-wrap: at the two desktop sizes (1280x800 and 1440x900) a button's or a tab's label stays on one line, and no word of
  // it breaks inside itself ("fi" over "t" in a 36px zoom button). A whole-card button that stacks a name over its
  // description (an audit block, a candidate card) is no label: its description may wrap, so it is skipped. So is a menu's
  // item (.ovm-l): a full-width row that wraps to its text, as sibling-button-mismatch reads it.
  if (innerWidth >= 1280) for (const root of scope) for (const el of root.querySelectorAll('button, a.btn, summary.btn, [role=tab]')) {
    if (!vis(el) || srOnly(el) || el.closest('svg, [data-vqa-overlay], [aria-hidden=true], .ovm-l, [role=menu]')) continue;
    const texts = []; { const tw = document.createTreeWalker(el, NodeFilter.SHOW_TEXT); for (let n = tw.nextNode(); n; n = tw.nextNode()) if ((n.textContent || '').trim() && n.parentElement && vis(n.parentElement) && !srOnly(n.parentElement)) texts.push(n); }
    const first = (n) => { const r = document.createRange(); r.selectNodeContents(n); const q = [...r.getClientRects()].find((x) => x.width > 0.5); return q ? q.top : NaN; };
    const lh0 = parseFloat(cs(el).fontSize) || 14; const starts = texts.map(first).filter((x) => !isNaN(x));
    if (starts.length > 1 && Math.max(...starts) - Math.min(...starts) >= lh0 * 0.6) continue; // a card: its parts stand on rows of their own
    for (const n of texts) { const t = n.textContent || '';
      const lh = parseFloat(cs(n.parentElement).fontSize) || 14; const r = document.createRange(); r.selectNodeContents(n);
      const tops = [...r.getClientRects()].filter((x) => x.width > 0.5).map((x) => x.top); if (!tops.length || Math.max(...tops) - Math.min(...tops) < lh * 0.6) continue;
      const cut = [...t.matchAll(/\S+/g)].find((m) => { const wr = document.createRange(); wr.setStart(n, m.index); wr.setEnd(n, m.index + m[0].length); const q = [...wr.getClientRects()].filter((x) => x.width > 0.5).map((x) => x.top); return q.length > 1 && Math.max(...q) - Math.min(...q) >= lh * 0.6; });
      add('label-wrap', el, cut ? `label breaks inside the word "${cut[0].slice(0, 30)}"` : `label "${t.trim().slice(0, 40)}" wraps onto more than one line`); break; } }
  // percent-encoded: no visible text carries an address's escaping (registry.pacto.demo%2Fstory/orders): a page names a
  // service by its name and decodes any reference it shows. Code, commands and form fields show their text as typed.
  for (const root of scope) { const tw = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const m = /%[0-9A-F]{2}/.exec(n.textContent || ''); const pe = n.parentElement;
      if (!m || !pe || pe.closest('script, style, noscript, template, textarea, pre, code, .code, .mono, kbd, [aria-hidden=true]') || !vis(pe) || srOnly(pe)) continue;
      add('percent-encoded', pe, `visible text carries "${m[0]}": "${n.textContent.trim().slice(0, 60)}"`); } }
  // table-column: no table column holding words is narrower than 6ch.
  for (const cell of document.querySelectorAll('th, td')) { if (!vis(cell) || srOnly(cell) || cell.closest('[aria-hidden=true]') || (cell.textContent || '').trim().length < 3) continue; const st = cs(cell);
    const ctx = (window.__vqaCtx ||= document.createElement('canvas').getContext('2d')); ctx.font = `${st.fontWeight} ${st.fontSize} ${st.fontFamily}`; const ch = ctx.measureText('0').width;
    const w = cell.getBoundingClientRect().width - (parseFloat(st.paddingLeft) || 0) - (parseFloat(st.paddingRight) || 0); if (w < 6 * ch - 0.5) add('table-column', cell, `column ${Math.round(w)}px wide, under 6ch (${Math.round(6 * ch)}px)`); }
  // mark-covers-text: in a drawing, a node's problem mark never sits on a label (an edge's own mark, .eg, rides its label).
  for (const svg of document.querySelectorAll('figure svg')) { if (!vis(svg)) continue; const marks = [...svg.querySelectorAll('.fn-g:not(.eg)')].filter((m) => m.getClientRects().length);
    if (!marks.length) continue; const words = [...svg.querySelectorAll('text')].filter((t) => (t.textContent || '').trim() && !t.closest('.fn-g') && t.getClientRects().length);
    for (const m of marks) { const r = m.getBoundingClientRect(); if (r.width < 1) continue; const hit = words.find((t) => { const q = t.getBoundingClientRect(); return Math.min(q.right, r.right) - Math.max(q.left, r.left) > 1 && Math.min(q.bottom, r.bottom) - Math.max(q.top, r.top) > 1; });
      if (hit) add('mark-covers-text', hit, `a mark covers "${hit.textContent.trim().slice(0, 30)}" in a drawing (${desc(m)})`); } }
  // figure-number: a bare count in a figure's lane or station is a filter link, or says it has none (data-nofilter).
  for (const n of document.querySelectorAll('figure .lane, figure .station, figure .fig-aside')) { if (!vis(n)) continue; const tw = document.createTreeWalker(n, NodeFilter.SHOW_TEXT);
    for (let t = tw.nextNode(); t; t = tw.nextNode()) if (/^\s*\+?\d[\d,]*\s*$/.test(t.textContent || '') && t.parentElement && vis(t.parentElement) && !t.parentElement.closest('a, button, [data-nofilter], [aria-hidden=true]')) add('figure-number', t.parentElement, 'a figure number is neither a link nor data-nofilter'); }
  // shell-reach: the sidebar runs to the window bottom; on a phone, the open navigation drawer does.
  { const side = document.getElementById('side'); if (side && vis(side)) { const r = side.getBoundingClientRect(); if (r.height > 0 && r.top < innerHeight && r.bottom < innerHeight - 2) add('shell-reach', side, `the sidebar ends at ${Math.round(r.bottom)}px, short of the window bottom (${innerHeight}px)`); } }
  window.__vqaLayoutCats(add, vis, srOnly, desc, ['too-close', 'list-rhythm']); // below; focus-ring-overlap runs only in its own job (layout-cats.mjs): focusing every control would blur the popover or menu another job holds open
  window.__vqaPathCats(add, vis, srOnly); // raw-code and dead-end, below
  return F;
};
// raw-code and dead-end (unified audit plan, amendment 2026-12-17), run by __vqa and alone by the path-coverage jobs
// (paths-lib.mjs: window.__vqaPathCats() returns their findings without the layout detectors' cost)
window.__vqaPathCats = function (add, vis, srOnly) {
  const out = []; add = add || ((cat, el, msg) => out.push({ cat, el: (el.tagName || '').toLowerCase() + (el.id ? '#' + el.id : '') + (typeof el.className === 'string' && el.className.trim() ? '.' + el.className.trim().split(/\s+/).slice(0, 2).join('.') : ''), msg }));
  vis = vis || ((el) => el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }));
  srOnly = srOnly || ((el) => { for (let a = el; a && a !== document.body; a = a.parentElement) { const r = a.getBoundingClientRect(); if (r.width <= 2 && r.height <= 2) return true; } return false; });
  // raw-code: no visible text shows a refusal code as written (the catalog's codes, window.__vqaCodes, synced from
  // docs/refusal-reference.md, which cmd/gendocs writes from pkg/refusal; raw-code.mjs fails on drift), and inside a
  // refusal or error no UpperCamel token stands where a person's words should be. Code views (pre, code, textarea, the
  // Code drawer) show files, never refusals. Amendment 2026-12-17 of the unified audit plan.
  { const CODES = window.__vqaCodes; const SKIP = 'pre, code, textarea, script, style, svg, .codeview, .cv, [data-vqa-overlay], #pacto-signin, .visually-hidden, .sr-only';
    const ERRC = '.ferr, .err, .cf-code, .cf-block, [role=alert], .callout.err, .callout.warn, .toast.err, [aria-invalid=true] + *';
    const CODE_RE = /\b[A-Z][A-Za-z0-9]{3,}\b/g;
    const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const t = n.data; if (!t || t.trim().length < 4) continue; const pe = n.parentElement; if (!pe || pe.closest(SKIP) || !vis(pe) || srOnly(pe)) continue;
      const inErr = !!pe.closest(ERRC); const hit = new Set();
      for (const m of t.match(CODE_RE) || []) if (CODES.has(m) && (inErr || /[a-z][A-Z]/.test(m))) hit.add(m); /* a one-word code (Refused) is a code only inside a refusal */
      if (inErr) { const m = t.trim().match(/\b([A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+)[.:]?$/); if (m) hit.add(m[1]); } /* an UpperCamel token followed by nothing human: the end of its text (a kind before a name is a word) */
      for (const m of hit) add('raw-code', pe, `the reader sees the code ${m}${CODES.has(m) ? '' : ' (UpperCamel, not in the catalog)'} as written: "${(pe.closest('p, li, div, section') || pe).textContent.trim().replace(/\s+/g, ' ').slice(0, 90)}"`); } }
  // raw-id (unified audit round 1, U24, RC22): no visible text shows a finding code (INTERFACE_PROTOCOL_MISMATCH), an
  // identity's prefix (oidc:, agent:) or a day-2 operation's generated name (payments-restart-50-restart): each reads
  // through the one humanizer (src/app/kit/human.ts). A name in mono (an environment variable, a key) is a value, not copy.
  { const SKIP = 'pre, code, kbd, textarea, script, style, svg, .mono, .codeview, .cv, [data-vqa-overlay], #pacto-signin, .visually-hidden, .sr-only';
    const RAW = [[/\b[A-Z][A-Z0-9]+(?:_[A-Z0-9]+){2,}\b/, 'a code'], [/(?:^|[\s(])(?:oidc|agent):[\w@.-]+/, "an identity's prefix"], [/\b[a-z][\w-]*-(restart|freeze|unfreeze|pause|resume|scale-override|rotate-secret)-\d+-\1\b/, "an operation's generated name"],
      // R13-07, R14-15, R16-14 (RC22): every form of the one list (window.__rawForms, src/app/kit/rawforms.ts) reads through
      // the humanizer too
      ...(window.__rawForms ?? []),
      // R14-13 (RC60): a placeholder never stands in a sentence for a figure ("it calls ….", "unknown services")
      [/\b(?:calls|uses|has|of|with|and|reads)\s+(?:…|\.\.\.)(?=[\s.,;]|$)/, 'a placeholder for a figure'], [/\bunknown\s+(?:services|dependencies|teams|changes|to-dos|targets|calls)\b/, "'unknown' as a count"]];
    const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    // a digest (maintainer finding 2026-12-29, the chain view's "mfa-service@sha256:2ba7…" titles and "sha256:a487…" lines):
    // mono is no excuse for it, every digest stood in a code element; the one id component (kit/Identifier.svelte, .idf),
    // which shortens it in its middle and offers copy, and a file shown as written are its only places
    const DIG = window.__rawForms?.find(([, w]) => w === 'digest')?.[0] ?? /\bsha256:[0-9a-f]{6,}/;
    const DSKIP = 'pre, textarea, script, style, .codeview, .cv, [data-vqa-overlay], #pacto-signin, .visually-hidden, .sr-only, .idf';
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const t = n.data; if (!t || t.trim().length < 4) continue; const pe = n.parentElement; if (!pe || !vis(pe) || srOnly(pe)) continue;
      const said = (what, m) => add('raw-id', pe, `the reader sees ${what} as written, ${m[0].trim()}: "${t.trim().replace(/\s+/g, ' ').slice(0, 90)}"`);
      if (!pe.closest(DSKIP)) { const m = t.match(DIG); if (m) said('digest', m); }
      if (pe.closest(SKIP)) continue;
      for (const [re, what] of RAW) { if (what === 'digest') continue; const m = t.match(re); if (m) said(what, m); } } }
  // dead-end: a notice, empty state, callout or refusal message that says something cannot happen (no, not, none, yet,
  // cannot, unknown, refused...) holds a link or an enabled button that moves the reader forward, inside it or in the
  // actions row right after it. A loading line (… / aria-busy) and a success are no dead ends. Amendment 2026-12-17.
  { const NOTE = '[role=note], [role=status], [role=alert], .empty, .cf-empty, .notice, .callout, .ferr, .cf-block, .empty-state, .none, .blocked, .why-not';
    const NEG = /\b(cannot|can't|could not|couldn't|unable|unknown|refused|refuses|unavailable|not available|not supported|not possible|no longer|yet|nothing (to|here|matches|found)|none (found|yet)|found no|holds no|reads no|has no|knows no|is not|isn't|failed|did not answer|blocked|only on)\b/i;
    const fwd = (r) => [...r.querySelectorAll('a[href], button, [role=button], [role=link], summary, input, select, textarea')].some((x) => vis(x) && !x.disabled && x.getAttribute('aria-disabled') !== 'true' && (x.tagName !== 'A' || !/^(#|javascript:)?$/.test(x.getAttribute('href') || '')));
    const seen = []; for (const el of document.querySelectorAll(NOTE)) { if (!vis(el) || srOnly(el) || el.closest('[data-vqa-overlay], #pacto-signin, #toast, svg, [aria-busy=true], [hidden], [inert], [aria-hidden=true]') /* a notice under a dialog on top (inert) is not the screen the reader acts on now */ || seen.some((s) => s.contains(el))) continue;
      const t = (el.innerText || '').trim().replace(/\s+/g, ' '); if (t.length < 8 || /…$|\.\.\.$/.test(t) || el.matches('.ok, .callout.ok, .g-ok') || !!el.querySelector('.g-ok') || /^✓/.test(t) || !NEG.test(t)) continue; seen.push(el);
      const next = el.nextElementSibling; const prev = el.previousElementSibling; /* a field's own error: its field is the way forward */ if (el.matches('.ferr') && prev && vis(prev) && [...(prev.matches('input, select, textarea') ? [prev] : prev.querySelectorAll('input, select, textarea'))].some((x) => !x.disabled && !x.readOnly)) continue; if (fwd(el) || (next && vis(next) && next.matches('.actions, .cf-nav, .ph-act, .btns, .row-act') && fwd(next))) continue;
      add('dead-end', el, `a notice with no way forward: "${t.slice(0, 110)}"`); } }
  // disabled-why (R11-16, RC02): a control the reader sees disabled says why beside it: its own title or aria-describedby,
  // or a reason line (.more, .callout, [role=status], [data-why]) in its group or right beside it. The current choice of a
  // toggle (aria-pressed=true) is no disabled action, nor a busy button, a pager at its end or a control in an overlay.
  { const WHY = '.more, .callout, [role=status], [role=note], [data-why], .why, .ferr, .hint';
    const said = (r, deep = true) => !!r && [...(r.matches?.(WHY) ? [r] : []), ...(deep ? r.querySelectorAll?.(WHY) ?? [] : [])].some((x) => vis(x) && (x.innerText || '').trim().length > 8);
    for (const b of document.querySelectorAll('button:disabled, [aria-disabled=true]')) {
      if (!vis(b) || srOnly(b) || b.matches('[aria-pressed=true], [aria-busy=true], [aria-current]:not([aria-current=false])') || b.closest('[data-vqa-overlay], #pacto-signin, #toast, svg, .pager, nav, [role=tablist], [inert], [aria-hidden=true], [aria-busy=true], header.topbar')) continue;
      if ((b.getAttribute('title') || '').trim() || b.getAttribute('aria-describedby')) continue;
      const g = b.closest('.actions, [role=group], .btns, .row-act, .ph-act, li, td, p') || b.parentElement;
      if (said(g) || said(g?.nextElementSibling, false) || said(g?.previousElementSibling, false) || said(g?.parentElement?.nextElementSibling, false)) continue;
      add('disabled-why', b, `a disabled control with no reason beside it: "${(b.innerText || b.getAttribute('aria-label') || '').trim().slice(0, 60)}"`); } }
  // toast-covers: a toast never stands over a control the reader could press (a toast over the side panel swallowed Ask for
  // access): every enabled control under its box, outside the toast and the top bar, is a finding
  { const t = document.querySelector('#toast'); if (t && !t.hidden && vis(t)) { const r = t.getBoundingClientRect();
    if (r.width && r.height) for (const el of document.querySelectorAll('button, a[href], input, select, textarea, summary, [role=button], [role=tab]')) {
      if (t.contains(el) || el.closest('header.topbar, #pacto-signin, [inert], [aria-hidden=true], [data-vqa-overlay]') || el.disabled || !vis(el)) continue;
      const b = el.getBoundingClientRect(); if (!b.width || !b.height) continue;
      if (b.left < r.right - 2 && b.right > r.left + 2 && b.top < r.bottom - 2 && b.bottom > r.top + 2) { /* the toast is on top there, and under it the control itself: a control the top bar or its own scroll box already hides there (scrolled out of a side panel, under the sticky bar) is not the toast's doing */ const hits = document.elementsFromPoint(Math.min(Math.max((b.left + b.right) / 2, r.left + 1), r.right - 1), Math.min(Math.max((b.top + b.bottom) / 2, r.top + 1), r.bottom - 1)); const under = hits.find((x) => !t.contains(x)); if (hits[0] && t.contains(hits[0]) && under && (under === el || el.contains(under))) add('toast-covers', el, `the toast stands over this control: "${(t.innerText || '').trim().slice(0, 60)}"`); } } } }
  return out;
};
// too-close, list-rhythm and focus-ring-overlap (visual direction A, maintainer feedback 8 and 10, 2026-12-17), run by
// __vqa and alone by layout-cats.mjs (window.__vqaLayoutCats(null, null, null, null, only) returns their findings).
// Every gap is measured between what paints: a box with a border, background or shadow, a replaced element or a control
// counts whole; any other box counts by its text and painted descendants (its ink), so padding is no gap.
window.__vqaLayoutCats = function (add, vis, srOnly, desc, only) {
  const out = []; const on = (c) => !only || only.includes(c);
  desc = desc || ((el) => (el.tagName || '').toLowerCase() + (el.id ? '#' + el.id : '') + (typeof el.className === 'string' && el.className.trim() ? '.' + el.className.trim().split(/\s+/).slice(0, 2).join('.') : '') + ` "${(el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)}"`);
  add = add || ((cat, el, msg) => out.push({ cat, el: desc(el), msg }));
  vis = vis || ((el) => el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }));
  srOnly = srOnly || ((el) => { for (let a = el; a && a !== document.body; a = a.parentElement) { const r = a.getBoundingClientRect(); if (r.width <= 2 && r.height <= 2) return true; } return false; });
  const csC = new Map(); const cs = (e) => { let s = csC.get(e); if (!s) { s = getComputedStyle(e); csC.set(e, s); } return s; };
  const SKIP = 'svg, table, [data-vqa-overlay], #pacto-signin, [aria-hidden=true], [inert], .visually-hidden, .sr-only';
  const REPL = /^(svg|img|canvas|video|input|select|textarea|iframe|progress|meter|button)$/;
  const FIELD = 'input:not([type=hidden]):not([type=checkbox]):not([type=radio]):not([type=range]), select, textarea';
  // a menu's rows and a listbox's options are one control's own choices, stacked edge to edge as a divided list is
  const JOINED = '[role=tablist], [role=radiogroup], [role=group], [role=toolbar], .seg, .tabs, .btn-group, .segmented, .toggle-group, .pager, .ovm-l, [role=menu], [role=listbox]';
  const CTL = 'a[href], button, input, select, textarea, summary, [role=button], [role=tab], [role=link], [role=option], [role=menuitem], [role=checkbox], [role=switch]';
  const side = (s, k) => parseFloat(s['border' + k + 'Width']) > 0 && s['border' + k + 'Style'] !== 'none';
  const painted = (e) => { const s = cs(e); return ['Top', 'Right', 'Bottom', 'Left'].some((k) => side(s, k)) || !/^(rgba\(0, 0, 0, 0\)|transparent)$/.test(s.backgroundColor) || s.boxShadow !== 'none'; };
  const flowKids = (p) => { const k = []; for (const c of p.children) { if (!vis(c) || srOnly(c)) continue; const s = cs(c); if (s.display === 'contents') { k.push(...flowKids(c)); continue; } if (s.position === 'absolute' || s.position === 'fixed' || c.matches('script, style, template')) continue; const r = c.getBoundingClientRect(); if (r.width < 1 || r.height < 1) continue; k.push(c); } return k; };
  const U = (u, r) => (u ? { left: Math.min(u.left, r.left), top: Math.min(u.top, r.top), right: Math.max(u.right, r.right), bottom: Math.max(u.bottom, r.bottom) } : { left: r.left, top: r.top, right: r.right, bottom: r.bottom });
  const textRects = (n) => { const rg = document.createRange(); rg.selectNodeContents(n); return [...rg.getClientRects()].filter((r) => r.width > 0.5 && r.height > 0.5); };
  const inkC = new Map();
  const ink = (el) => { if (inkC.has(el)) return inkC.get(el); let u = null;
    if (REPL.test(el.localName) || painted(el)) u = U(null, el.getBoundingClientRect());
    else for (const n of el.childNodes) { if (n.nodeType === 3) { if (n.data.trim()) for (const r of textRects(n)) u = U(u, r); } else if (n.nodeType === 1 && vis(n) && cs(n).position !== 'fixed' && !srOnly(n)) { const r = ink(n); if (r) u = U(u, r); } }
    if (u && cs(el).overflowX !== 'visible') { const b = el.getBoundingClientRect(); u = { left: Math.max(u.left, b.left), top: u.top, right: Math.min(u.right, b.right), bottom: u.bottom }; } /* text an ellipsis cuts ends at its box, not where the hidden text would run */
    inkC.set(el, u); return u; };
  const hasText = (el) => (el.innerText || '').replace(/[^\p{L}\p{N}]/gu, '').length > 0;
  const gapOf = (A, B) => { const dx = Math.max(B.left - A.right, A.left - B.right), dy = Math.max(B.top - A.bottom, A.top - B.bottom); return dy < -1 && dx >= -1 ? { g: dx, ax: 'x' } : dx < -1 && dy >= -1 ? { g: dy, ax: 'y' } : null; }; // side by side, or one above the other; overlaps and corners are not gaps
  const facingBorder = (a, b, ax) => { const A = a.getBoundingClientRect(), B = b.getBoundingClientRect(); const [x, y] = ax === 'x' ? (A.left < B.left ? [a, b] : [b, a]) : (A.top < B.top ? [a, b] : [b, a]); return ax === 'x' ? side(cs(x), 'Right') || side(cs(y), 'Left') : side(cs(x), 'Bottom') || side(cs(y), 'Top'); };
  const mode = (xs) => { const m = new Map(); for (const x of xs) m.set(x, (m.get(x) || 0) + 1); let best = null, n = 0, tie = false; for (const [k, c] of m) { if (c > n) { best = k; n = c; tie = false; } else if (c === n) tie = true; } return !tie && n >= 2 ? best : null; };
  const LISTS = [...document.body.querySelectorAll('*')].filter((el) => !el.closest(SKIP) && (/flex|grid/.test(cs(el).display) || /^(ul|ol|menu|dl)$/.test(el.localName) || el.getAttribute('role') === 'list'));
  const seen = new Set(); const pairKey = (a, b) => desc(a) + '|' + desc(b);
  // an inline list: a list element, or a box of inline-block items, whose items flow inline (a sentence's links are no list)
  const inlineList = (el) => { const K = [...el.children].filter((c) => vis(c) && cs(c).position !== 'absolute'); return K.length >= 2 && (/^(ul|ol|menu|dl)$/.test(el.localName) || el.getAttribute('role') === 'list' ? K.some((c) => /^inline/.test(cs(c).display)) : K.every((c) => /^inline-(block|flex|grid)$/.test(cs(c).display)) && ![...el.childNodes].some((n) => n.nodeType === 3 && n.data.trim())); };
  // too-close: the items of a flex, grid or inline list keep --space-2 (8px) between them on both axes, --space-3 (12px)
  // below a form control; a form field (label, control, help: the largest box that holds only that control) keeps 12px
  // before the block after it. A joined control (a segmented control, a button group, tabs) and a divided list (touching rows
  // that share a border) are exempt, a label is its control's own part, and an item without text that is no control (a sample, an icon) is its neighbour's own part (list-rhythm).
  if (on('too-close')) {
    for (const p of LISTS) { if (!vis(p) || srOnly(p) || p.matches(CTL + ', ' + JOINED + ', label, .chip, .badge, code, h1, h2, h3, h4, h5, h6, p, li, [role=listitem], [role=row], dt, dd, td, th') || !(/flex|grid/.test(cs(p).display) || inlineList(p))) continue; /* an item's own parts (a row's name and line, a value and its copy button, an identifier's head and tail around its ellipsis: one code value) are one item */
      const K = flowKids(p).slice(0, 40); if (K.length < 2 || (K.length === 2 && /^inline-(flex|grid)$/.test(cs(p).display))) continue;
      const T = K.map((k) => k.matches(CTL) || !!k.querySelector(FIELD) || hasText(k));
      for (let i = 0; i < K.length; i++) for (let j = i + 1; j < K.length; j++) { if (!T[i] || !T[j]) continue; const A = ink(K[i]), B = ink(K[j]); if (!A || !B) continue; const g = gapOf(A, B); if (!g) continue;
        const up = g.ax === 'y' && B.top < A.top ? K[j] : K[i]; const need = g.ax === 'y' && (up.matches(FIELD) || up.querySelector(FIELD)) ? 12 : 8; if (g.g >= need - 0.5) continue;
        if (Math.abs(g.g) <= 1 && facingBorder(K[i], K[j], g.ax)) continue;
        if (g.ax === 'y' && B.top < A.top && (cs(K[i]).position === 'sticky' || cs(K[j]).position === 'sticky')) continue; /* a stuck sticky bar (a drawer's Close) sits where the scroll puts it, above content that comes before it and scrolls under it: no gap of the layout */
        seen.add(pairKey(K[i], K[j])); add('too-close', K[i], `${Math.max(0, Math.round(g.g))}px from ${desc(K[j])} ${g.ax === 'x' ? 'beside' : 'above or below'} it in ${desc(p).split(' "')[0]} (needs ${need}px)`); } }
    for (const c of document.querySelectorAll(FIELD)) { if (!vis(c) || srOnly(c) || c.closest(SKIP + ', ' + JOINED)) continue;
      let f = c; while (f.parentElement && f.parentElement !== document.body && f.parentElement.querySelectorAll(FIELD).length === 1 && !f.parentElement.matches('form, dialog, [role=dialog], main, #app, section')) f = f.parentElement;
      let nx = f.nextElementSibling; while (nx && (!vis(nx) || srOnly(nx) || /^(absolute|fixed)$/.test(cs(nx).position) || /^(inline|contents|none)$/.test(cs(nx).display))) nx = nx.nextElementSibling; if (!nx || seen.has(pairKey(f, nx))) continue;
      const A = ink(f), B = ink(nx); if (!A || !B || B.top < A.bottom - 2 && B.left >= A.right) continue; const g = B.top - A.bottom; if (g >= 11.5 || g < -2 || A.right <= B.left || B.right <= A.left) continue;
      add('too-close', f, `a form field sits ${Math.max(0, Math.round(g))}px above ${desc(nx)} (needs 12px after a form control)`); }
  }
  // list-rhythm: siblings of one list (same parent, same tag, role and classes) share their layout: in one row the same
  // top or the same baseline (±1px), and an item made of a sample (icon, glyph, swatch, line) and a label puts them the
  // same way round, side by side or stacked alike, at the same gap and the same vertical offset. The odd sibling fails.
  if (on('list-rhythm')) {
    const sig = (e) => [e.localName, e.getAttribute('role') || '', [...e.classList].filter((c) => !/^(on|off|active|sel|selected|current|cur|open|is-|has-|ok|err|warn|bad|good|unknown|g-|st-|k-)/.test(c)).sort().join('.')].join('|');
    const sample = (it) => { if ([...it.querySelectorAll('*')].filter((e) => !e.parentElement.closest('svg')).length > 6) return null; /* a pair item: a sample and a label, not a row or a card */ for (const e of [...it.children, ...(it.firstElementChild?.children || [])]) { if (!vis(e)) continue; const r = e.getBoundingClientRect(); if (r.width < 2 || r.height < 2 || r.width > 40 || r.height > 40) continue; const t = (e.textContent || '').trim(); if (/^(svg|img|canvas|i)$/.test(e.localName) || (e.getAttribute('aria-hidden') === 'true' && t.length <= 2) || (!t && painted(e))) return e; } return null; };
    const base = (it, not) => { const tw = document.createTreeWalker(it, NodeFilter.SHOW_TEXT); for (let n = tw.nextNode(); n; n = tw.nextNode()) { if (!n.data.trim() || (not && not.contains(n)) || !n.parentElement || !vis(n.parentElement)) continue; const r = textRects(n)[0]; if (r) return r; } return null; };
    const label = (it, s) => { let u = null; const tw = document.createTreeWalker(it, NodeFilter.SHOW_TEXT); for (let n = tw.nextNode(); n; n = tw.nextNode()) { if (!n.data.trim() || s.contains(n) || !n.parentElement || !vis(n.parentElement) || srOnly(n.parentElement)) continue; /* a visually hidden name has no place on screen */ for (const r of textRects(n)) u = U(u, r); } return u; };
    for (const p of LISTS) { if (!vis(p) || srOnly(p) || p.matches(CTL)) continue; const K = flowKids(p); if (K.length < 3) continue;
      const G = new Map(); for (const k of K) { const s = sig(k); if (!G.has(s)) G.set(s, []); G.get(s).push(k); }
      for (const g of G.values()) { if (g.length < 3) continue; const bad = new Set();
        // the sample and label structure
        const st = g.map((it) => { const s = sample(it); if (!s) return null; const L = label(it, s); if (!L) return null; const S = s.getBoundingClientRect(); const fl = base(it, s); const row = Math.min(S.bottom, fl ? fl.bottom : L.bottom) - Math.max(S.top, fl ? fl.top : L.top) > 0;
          const shape = row ? (S.left < L.left ? 'the sample left of the label' : 'the sample right of the label') : (S.top < L.top ? 'the sample above the label' : 'the sample below the label');
          const gap = Math.round(row ? (S.left < L.left ? L.left - S.right : S.left - L.right) : (S.top < L.top ? L.top - S.bottom : S.top - L.bottom)); return gap < -1 ? null : { shape, gap, off: row && fl ? Math.round((S.top + S.bottom) / 2 - (fl.top + fl.bottom) / 2) : 0 }; });
        if (st.filter(Boolean).length >= 3) { const ms = mode(st.filter(Boolean).map((x) => x.shape));
          const shapes = new Map(); for (const x of st) if (x) shapes.set(x.shape, (shapes.get(x.shape) || 0) + 1);
          if (!ms && shapes.size > 1) { g.forEach((it) => bad.add(it)); add('list-rhythm', p, `its items mix ${[...shapes].map(([k, c]) => `${k} (${c})`).join(' and ')}: no one way round`); } /* an even split has no odd sibling: the list fails once */
          if (ms) { const same = st.map((x) => x && x.shape === ms); const mg = mode(st.filter((x, i) => same[i]).map((x) => x.gap)), mo = mode(st.filter((x, i) => same[i]).map((x) => x.off));
            g.forEach((it, i) => { const x = st[i]; if (!x) return; let why = '';
              if (x.shape !== ms) why = `${x.shape} where its siblings put ${ms}`; else if (mg !== null && Math.abs(x.gap - mg) > 1) why = `${x.gap}px between sample and label where its siblings keep ${mg}px`; else if (mo !== null && Math.abs(x.off - mo) > 1) why = `its sample sits ${x.off - mo}px off its siblings' line`;
              if (why) { bad.add(it); add('list-rhythm', it, `odd sibling in ${desc(p).split(' "')[0]}: ${why}`); } }); } }
        // alignment and spacing within a row: the same top or baseline (±1px), the same gap to the next item
        const rows = []; for (const it of g) { const r = it.getBoundingClientRect(); const row = rows.find((w) => Math.min(w.b, r.bottom) - Math.max(w.t, r.top) > Math.min(w.b - w.t, r.height) / 2); if (row) row.items.push(it); else rows.push({ t: r.top, b: r.bottom, items: [it] }); }
        // aligned is any of: the same top, first baseline, last baseline or bottom (a row of sized marks over bottom-aligned
        // names lines up on its names); the odd sibling is off on every one its row agrees on
        const lastBase = (it) => { let r = null; const tw = document.createTreeWalker(it, NodeFilter.SHOW_TEXT); for (let n = tw.nextNode(); n; n = tw.nextNode()) { if (!n.data.trim() || !n.parentElement || !vis(n.parentElement)) continue; const rs = textRects(n); if (rs.length) r = rs[rs.length - 1]; } return r; };
        for (const w of rows) { if (w.items.length < 3) continue; const I = w.items.map((it) => { const r = ink(it), b = base(it), l = lastBase(it); return { top: r ? Math.round(r.top) : null, bot: r ? Math.round(r.bottom) : null, bl: b ? Math.round(b.bottom) : null, ll: l ? Math.round(l.bottom) : null }; });
          const M = {}; for (const k of ['top', 'bot', 'bl', 'll']) M[k] = mode(I.map((x) => x[k]));
          w.items.forEach((it, i) => { if (bad.has(it)) return; const x = I[i]; if (M.top === null || x.top === null) return; const off = ['top', 'bot', 'bl', 'll'].every((k) => M[k] === null || x[k] === null || Math.abs(x[k] - M[k]) > 1); if (off) { bad.add(it); add('list-rhythm', it, `odd sibling in ${desc(p).split(' "')[0]}: sits ${x.top - M.top}px off its row's top, baselines and bottom`); } });
          // the gap to the next item counts only between items next to each other: two arrows with a station or a chip between
          // them sit as far apart as what is between them is wide
          if (w.items.some((it, i) => i && K.indexOf(it) !== K.indexOf(w.items[i - 1]) + 1)) continue;
          const xs = w.items.map((it) => it.getBoundingClientRect()).sort((a, b) => a.left - b.left); const gs = xs.slice(1).map((r, i) => Math.round(r.left - xs[i].right)); const mgp = mode(gs);
          if (mgp !== null && gs.length >= 2) gs.forEach((v, i) => { const it = w.items.find((e) => e.getBoundingClientRect().left === xs[i + 1].left); if (it && !bad.has(it) && Math.abs(v - mgp) > 1) { bad.add(it); add('list-rhythm', it, `odd sibling in ${desc(p).split(' "')[0]}: ${v}px from the item before it where its row keeps ${mgp}px`); } }); } } }
  }
  // dead-column (maintainer finding 2026-12-26, Home's hole under the map): in a row of columns side by side (a grid or
  // flex row whose children start level, each at least 200px wide), a column whose ink ends more than max(30% of the
  // viewport height, 240px) above its tallest sibling's leaves a dead area beside it. A sticky column travels with the page
  // beside its sibling, and so does a sticky part of a column whose box runs to the sibling's foot (the drawing of Home in
  // its column), so they leave none; an area another child of the row fills is no dead area either. A drawing's own columns (inside a
  // figure, but for the figure's body beside its aside) are its layout, not the page's; a taller sibling that is sticky and no
  // taller than the screen is a panel the screen tall, not content running on; and layout-cats.mjs reads the page as it opens: a fold the reader opens is theirs.
  if (on('dead-column')) { const vh = innerHeight; const min = Math.max(0.3 * vh, 240);
    for (const p of LISTS) { if (!vis(p) || srOnly(p) || !p.closest('#main') || (p.closest('figure, [role=img]') && !p.matches('.fbody')) || /^(ul|ol|menu|dl)$/.test(p.localName)) continue; const s = cs(p); if (!/flex|grid/.test(s.display) || (/flex/.test(s.display) && /column/.test(s.flexDirection))) continue;
      const K = flowKids(p).filter((k) => k.getBoundingClientRect().width >= 200); if (K.length < 2) continue;
      const R = K.map((k) => ({ k, b: k.getBoundingClientRect(), i: ink(k) })).filter((x) => x.i);
      for (const a of R) { const peers = R.filter((x) => x !== a && Math.abs(x.b.top - a.b.top) <= 16 && (x.b.left >= a.b.right - 1 || x.b.right <= a.b.left + 1)); if (!peers.length) continue;
        const t = peers.reduce((m, x) => (x.i.bottom > m.i.bottom ? x : m)); const gap = t.i.bottom - a.i.bottom; if (gap <= min || (cs(t.k).position === 'sticky' && t.b.height <= vh) || [a.k, ...a.k.querySelectorAll('*')].some((e) => cs(e).position === 'sticky' && vis(e) && e.parentElement.getBoundingClientRect().bottom >= t.i.bottom - 1)) continue; /* a sticky part whose box runs to the sibling's foot travels the area */
        const area = { left: a.b.left, right: a.b.right, top: a.i.bottom + 1, bottom: t.i.bottom - 1 };
        if (R.some((x) => x !== a && x.b.left < area.right - 1 && x.b.right > area.left + 1 && x.b.top < area.bottom && x.b.bottom > area.top)) continue;
        add('dead-column', a.k, `ends ${Math.round(gap)}px above ${desc(t.k).split(' "')[0]} beside it, leaving that much empty (more than ${Math.round(min)}px)`); } } }
  // overflow (maintainer finding 2026-12-29, the Audit log's chain view: "sha256:a4877853cf5a…" ran past its card's edge
  // and a title broke as "mfa-service@sha25 / 6:2ba7…"). spill and clip measured a text against its own block box only, and
  // a flex item sized to its max-content (align-items: flex-start, white-space: nowrap) is as wide as its text: the text
  // fit its box while the box ran out of the card, so neither fired. Here every visible text is measured against the box
  // a person sees it in: the nearest ancestor that paints an edge (a border on every side, a background or a shadow) or
  // clips, up to the first one that scrolls (content that scrolls is reachable). Text past that box's border box fails;
  // so does text a clipping box cuts where no ellipsis paints (an ellipsis is truncation, trunc-no-title's), and a painted box whose
  // scrollWidth runs past its clientWidth with overflow visible. An identifier (a digest, a name@ref, a registry path, an
  // id with digits) broken across two lines fails too: a token is read and copied whole, never split by overflow-wrap.
  if (on('overflow')) {
    const edged = (e) => { const s = cs(e); return ['Top', 'Right', 'Bottom', 'Left'].every((k) => side(s, k) && !/^(rgba\(0, 0, 0, 0\)|transparent)$/.test(s['border' + k + 'Color'])) || !/^(rgba\(0, 0, 0, 0\)|transparent)$/.test(s.backgroundColor) || s.boxShadow !== 'none'; };
    const clips = (e) => /hidden|clip/.test(cs(e).overflowX + cs(e).overflowY), scrolls = (e) => /auto|scroll/.test(cs(e).overflowX + cs(e).overflowY);
    const FILE = 'pre, textarea, .codeview, .cv, [contenteditable]'; // a file shown as written scrolls or wraps as its view says
    const ID = /^(?=.*(?:[:@/]|\d.*[a-z]|[a-z].*\d))[\w.@:/+-]{8,}$/i; // a token with a separator or letters and digits mixed
    const flagged = new Set();
    const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, { acceptNode: (n) => (n.data.trim() ? 1 : 2) });
    for (let n = tw.nextNode(); n; n = tw.nextNode()) {
      const pe = n.parentElement; if (!pe || pe.closest(SKIP + ', script, style, noscript, template, option, ' + FILE) || !vis(pe) || srOnly(pe)) continue;
      const rg = document.createRange(); rg.selectNodeContents(n); const rects = [...rg.getClientRects()].filter((x) => x.width > 0.5 && x.height > 0.5); if (!rects.length || rects.every((x) => x.right < 0 || x.left > innerWidth)) continue; /* moved off the screen (a skip link until it is focused) */
      let blk = pe; while (blk && blk !== document.body && /^(inline|contents)$/.test(cs(blk).display)) blk = blk.parentElement;
      let box = null; for (let a = blk; a && a !== document.documentElement; a = a.parentElement) { if (scrolls(a)) break; if (clips(a) || edged(a)) { box = a; break; } if (cs(a).position === 'fixed') break; }
      if (box && !flagged.has(box)) { const b = box.getBoundingClientRect(); let over = 0, dir = '';
        for (const x of rects) { if (x.right - b.right > over) { over = x.right - b.right; dir = 'right'; } if (b.left - x.left > over) { over = b.left - x.left; dir = 'left'; } if (x.bottom - b.bottom > over) { over = x.bottom - b.bottom; dir = 'bottom'; } }
        if (over > 1.5) { const s = cs(blk); const ell = s.textOverflow === 'ellipsis' && /hidden|clip/.test(s.overflowX) && !/flex|grid/.test(s.display) && dir === 'right';
          if (!(clips(box) && ell) && !(s.webkitLineClamp && s.webkitLineClamp !== 'none')) { flagged.add(box); add('overflow', box, `text "${n.data.trim().slice(0, 48)}" runs ${Math.round(over)}px past the ${dir} edge of ${clips(box) ? 'the box that cuts it' : 'its box'}`); } } }
      // a token broken across lines
      if (rects.length > 1) for (const m of n.data.matchAll(/\S+/g)) { const tok = m[0].replace(/^[("'[]+|[)"'\],.;:…]+$/g, ''); if (!ID.test(tok) || /^https?:\/\//.test(tok) && tok.length > 60) continue;
        const r2 = document.createRange(); r2.setStart(n, m.index); r2.setEnd(n, m.index + m[0].length);
        const tops = new Set([...r2.getClientRects()].filter((x) => x.width > 0.5).map((x) => Math.round(x.top))); if (tops.size < 2) continue;
        // where the line breaks: a break after a separator (payments-|service, registry/|path) is the token's own; one between
        // two letters or digits (sha25|6) cuts the token, as overflow-wrap: anywhere or word-break: break-all do
        const top = (i) => { const c = document.createRange(); c.setStart(n, m.index + i); c.setEnd(n, m.index + i + 1); const q = [...c.getClientRects()].find((x) => x.width > 0.1); return q ? Math.round(q.top) : null; };
        let cut = -1; for (let i = 1, t0 = top(0); i < m[0].length; i++) { const t = top(i); if (t === null) continue; if (t0 !== null && t !== t0 && /[A-Za-z0-9]/.test(m[0][i - 1]) && /[A-Za-z0-9]/.test(m[0][i])) { cut = i; break; } t0 = t; }
        if (cut > 0) { add('overflow', blk, `the identifier "${tok.slice(0, 48)}" breaks inside itself, "${m[0].slice(Math.max(0, cut - 6), cut)} / ${m[0].slice(cut, cut + 6)}" (overflow-wrap ${cs(blk).overflowWrap}, word-break ${cs(blk).wordBreak})`); break; } }
    }
    // a painted box with overflow visible whose content runs past it (scrollWidth > clientWidth)
    for (const e of document.body.querySelectorAll('*')) { if (flagged.has(e) || e.closest(SKIP + ', ' + FILE) || clips(e) || scrolls(e) || !edged(e) || /^(inline|contents|none)$/.test(cs(e).display) || REPL.test(e.localName)) continue;
      if (e.scrollWidth > e.clientWidth + 2 && e.clientWidth > 0 && vis(e) && !srOnly(e)) { const b = e.getBoundingClientRect(); const flows = (c) => { for (let a = c; a && a !== e; a = a.parentElement) if (/absolute|fixed/.test(cs(a).position) || scrolls(a) || clips(a)) return false; return true; }; /* a positioned layer (a popover, a tooltip) is no content of the box */
        const far = [...e.querySelectorAll('*')].find((c) => vis(c) && c.getBoundingClientRect().width > 0 && c.getBoundingClientRect().right > b.right + 2 && flows(c));
        if (far) { flagged.add(e); add('overflow', e, `content runs ${Math.round(e.scrollWidth - e.clientWidth)}px past its box (scrollWidth ${e.scrollWidth} > clientWidth ${e.clientWidth}): ${desc(far).slice(0, 60)}`); } } }
  }
  // focus-ring-overlap: focus each control in turn (no scroll); its outline box (outline-width + outline-offset around
  // its border box) never intersects a neighbouring block (the siblings of the control and of its three nearest
  // ancestors, by what they paint); a control touching it (a joined control) is exempt. Focus goes
  // back where it was.
  if (on('focus-ring-overlap')) { const prev = document.activeElement; let n = 0;
    for (const el of document.querySelectorAll(CTL + ', [tabindex]:not([tabindex="-1"])')) { if (n >= 400) break; if (!vis(el) || srOnly(el) || el.disabled || el.closest(SKIP.replace('svg, ', '') + ', [data-vqa-overlay]')) continue; n++;
      el.focus({ preventScroll: true }); if (document.activeElement !== el) continue; const s = getComputedStyle(el); const ow = s.outlineStyle === 'none' ? 0 : parseFloat(s.outlineWidth) || 0; const ext = ow + (ow ? parseFloat(s.outlineOffset) || 0 : 0); if (ext <= 0.5) continue;
      const r = el.getBoundingClientRect(); const R = { left: r.left - ext, top: r.top - ext, right: r.right + ext, bottom: r.bottom + ext };
      let hit = null; for (let a = el, k = 0; a && a.parentElement && k < 4 && !hit; a = a.parentElement, k++) { for (const sb of a.parentElement.children) { if (sb === a || sb.contains(el) || !vis(sb) || srOnly(sb) || /^(inline|contents|none)$/.test(cs(sb).display) || /^(absolute|fixed)$/.test(cs(sb).position)) continue; const B = ink(sb); if (!B) continue;
        const ix = Math.min(R.right, B.right) - Math.max(R.left, B.left), iy = Math.min(R.bottom, B.bottom) - Math.max(R.top, B.top); const own = Math.min(r.right, B.right) - Math.max(r.left, B.left) > 0.5 && Math.min(r.bottom, B.bottom) - Math.max(r.top, B.top) > 0.5;
        const sr = sb.getBoundingClientRect(); const joined = sb.matches(CTL) && Math.max(sr.left - r.right, r.left - sr.right, sr.top - r.bottom, r.top - sr.bottom) <= 1; /* a joined control: its touching neighbour shares the ring's edge */
        if (ix > 0.5 && iy > 0.5 && !own && !joined) { hit = sb; break; } } }
      if (hit) add('focus-ring-overlap', el, `its focus ring (${ow}px + ${ext - ow}px offset) runs over ${desc(hit)}`); }
    if (document.activeElement !== prev) { document.activeElement?.blur?.(); if (prev && prev !== document.body) prev.focus?.({ preventScroll: true }); } }
  return out;
};
// worst-case values injected into the rendered DOM
window.__vqaLong = function () { window.__vqaLongOn = true;
  const LONG = 'payments-reconciliation-ledger-synchronization-worker-eu-west-1';
  const swaps = [
    [/^[a-z][a-z0-9]*(-[a-z0-9]+){1,4}$/, LONG],
    [/^[\w.+-]+@[\w.-]+$/, 'platform-reliability-engineering-oncall@payments-infrastructure.acme-corporation.io'],
    [/^sha256:[0-9a-f]{4,}…?$/, 'sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08'],
    [/^(oci:\/\/)?[a-z0-9.-]+\.[a-z]{2,}(:\d+)?\/[\w./-]+(:[\w.-]+)?$/, 'oci://registry.internal.platform.acme-corporation.io:5000/platform-team/contracts/payments-reconciliation-ledger-synchronization-worker:4.12.0-rc.1'],
  ];
  const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT); let n, c = 0;
  while ((n = tw.nextNode())) { const pe = n.parentElement; if (!pe || pe.closest('script,style,svg,textarea,.side nav')) continue; const t = n.data.trim(); if (t.length < 4) continue; for (const [re, v] of swaps) if (re.test(t)) { n.data = n.data.replace(t, v); c++; break; } }
  for (const pre of document.querySelectorAll('pre, code')) if (pre.textContent.length > 20) { pre.append(document.createTextNode('\n  image: oci://registry.internal.platform.acme-corporation.io:5000/platform-team/contracts/payments-reconciliation-ledger-synchronization-worker@sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08')); c++; }
  // many chips
  for (const ch of document.querySelectorAll('.chips, .chipl, .tags')) { const k = ch.firstElementChild; if (k) for (let i = 0; i < 12; i++) ch.append(k.cloneNode(true)); }
  return c;
};
// what the last click opened (dialog, drawer, zoomed map or detail, popover, menu): is its heading on screen, under the
// top bar, and does it hold focus? Call __openMark() before the click and __opened() after it.
window.__OPEN_SEL = '.mt-card, [role=dialog], .dlg, .drawer, .mt-wrap.zoomed, .aud-zoom, .src-zoom, .zoomed, .lbx-pop:not([hidden]), .ovm-l, .create-l, [role=menu], [role=listbox], .panel.open, [data-zoom-open]';
window.__openMark = function () { window.__pre = new Set([...document.querySelectorAll(window.__OPEN_SEL)].filter((x) => x.checkVisibility())); window.__preY = scrollY; };
window.__opened = function () {
  const all = [...document.querySelectorAll(window.__OPEN_SEL)].filter((x) => x.checkVisibility() && x.getBoundingClientRect().height > 4 && !(window.__pre || new Set()).has(x));
  const outer = all.filter((x) => !all.some((y) => y !== x && y.contains(x))); const c = all.find((x) => x.matches('.mt-card')) || outer.pop(); if (!c) return null; // a zoom's detail card is what the user came for
  const h = c.querySelector('#mtc-h, h1, h2, h3, h4, [role=heading], legend, .mt-bar, .dlg-h, header') || c; const r = h.getBoundingClientRect();
  const tb = document.querySelector('header.topbar')?.getBoundingClientRect().bottom || 0; const a = document.activeElement;
  const name = `${c.tagName.toLowerCase()}.${String(c.className?.baseVal ?? c.className).trim().split(/\s+/).slice(0, 2).join('.')}`;
  return { name, heading: `${h.tagName.toLowerCase()} "${(h.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)}"`, top: Math.round(r.top), bottom: Math.round(r.bottom), tb: Math.round(tb), vh: innerHeight, inView: r.bottom > tb + 4 && r.top < innerHeight - 4, focusIn: !!a && a !== document.body && (c.contains(a) || h.contains(a)), focusOnHeading: !!a && (a === h || h.contains(a)), y: Math.round(scrollY) };
};
// settle: resolve once the DOM has been quiet for `quiet` ms (or after `max` ms), then two frames. Replaces fixed sleeps.
// the page draws its heading before the demo's engine boots (it can take seconds under load; boot.js sets __pactoServe when
// it answers, and a live dashboard runs no boot.js): settling starts once the page has a heading and the engine answers,
// so DOM quiet before the data never counts as settled
function pageUp() { return !!document.querySelector('h1') && (typeof window.__pactoServe === 'function' || typeof window.__pactoReady === 'undefined'); }
window.__settle = function (quiet = 120, max = 1500) { if (pageUp()) return settleNow(quiet, max);
  return new Promise((res) => { const go = () => { clearInterval(poll); clearTimeout(cap); settleNow(quiet, max).then(res); };
    const poll = setInterval(() => pageUp() && go(), 100); const cap = setTimeout(go, 20000); }); };
function settleNow(quiet, max) { return new Promise((res) => { let t, done = false; const fin = (force) => { if (done) return; if (force !== true && (document.querySelector('[aria-busy=true]') || window.__pactoFactsBusy?.() || document.fonts?.status === 'loading')) { t = setTimeout(fin, quiet); return; } /* the real build's page region is busy while its data reads: quiet then means waiting, not settled */ done = true; mo.disconnect(); clearTimeout(t); clearTimeout(cap); requestAnimationFrame(() => requestAnimationFrame(() => res(true))); };
  const mo = new MutationObserver(() => { clearTimeout(t); t = setTimeout(fin, quiet); }); mo.observe(document.documentElement, { subtree: true, childList: true, attributes: true, characterData: true }); t = setTimeout(fin, quiet);
  /* max caps a page that keeps drawing; a part still reading (aria-busy) or a face still loading is waited for up to 15s: a slow runner reads late, and a face that swaps in moves the page */
  const t0 = Date.now(), capf = () => { if ((document.querySelector('[aria-busy=true]') || window.__pactoFactsBusy?.() || document.fonts?.status === 'loading') && Date.now() - t0 < 15000) cap = setTimeout(capf, quiet); else fin(true); }; let cap = setTimeout(capf, max); }); };

// visible actions on the page with a target signature (href, or data-* action attributes) and their visible label
window.__actions = function (scope = [document.body]) { const out = []; const IGN = /^data-(ap-done|ap-row|dd|sweep|zt|vqa|tip|mup)/;
  for (const root of scope) for (const el of root.querySelectorAll('button, a.btn, a[href].chipl, [role=button]')) { if (!el.checkVisibility() || el.closest('svg, [data-vqa-overlay], [role=dialog]:not(.cf-rail), .lbx-pop, .ovm-l, [role=menu], [role=listbox]')) continue;
    if (!(el.textContent || '').trim()) continue;
    // the label as drawn: text pieces joined with a space only where a visible gap (> 3px) separates them, so "{ }Code" and "{ } Code" differ
    let label = '', last = null; const tw = document.createTreeWalker(el, NodeFilter.SHOW_TEXT); for (let n; (n = tw.nextNode());) { const t = n.data.replace(/\s+/g, ' '); if (!t.trim()) continue; const rg = document.createRange(); rg.selectNodeContents(n); const q = [...rg.getClientRects()].filter((x) => x.width > 0.5); if (!q.length) continue; const first = q[0]; label += last && first.left - last.right > 3 && Math.abs(first.top - last.top) < 8 ? ' ' + t : last && Math.abs(first.top - last.top) >= 8 ? ' ' + t : t; last = q[q.length - 1]; }
    label = label.replace(/\s+/g, ' ').trim(); if (!label) continue;
    const data = [...el.attributes].filter((a) => a.name.startsWith('data-') && !IGN.test(a.name)).map((a) => a.name + '=' + a.value).sort().join(' ');
    const href = el.getAttribute('href'); const target = el.classList.contains('apb') ? '' : [href && href !== '#' ? 'href=' + href : '', data].filter(Boolean).join(' ');
    out.push({ el, label, target, key: el.classList.contains('apb') ? 'agent-prompt' : el.matches('[data-code], .code-btn') ? 'code' : target, list: !!el.closest('li, tr, dd, .cf-card, .card li') || [...el.parentElement.children].filter((x) => x.tagName === el.tagName && x.className === el.className).length >= 3 }); /* an item of a repeated list (chips, rows) */ }
  return out; };

// duplicate-control (maintainer, 2026-12-20: the Audit log showed Ask an agent twice): one screen (the page, or the dialog
// on top) never draws two visible controls with the same accessible name and the same action. The action is what the
// control does, not which row it acts on: a link's target, else a button's popup and the names of its data-* attributes
// (their values name the object). Controls repeated once per row of a list (li, tr, a row or a card) act on their own row
// and are left out.
window.__vqaDupCtl = async function () {
  const vis = (x) => x.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert], .visually-hidden, .sr-only');
  const dlgs = [...document.querySelectorAll('#dlg-root [role=dialog], #dlg-root .dlg, dialog[open]')].filter(vis);
  const root = dlgs.pop() || document.querySelector('main') || document.body;
  const name = (x) => (x.getAttribute('aria-label') || x.textContent || x.getAttribute('title') || '').trim().replace(/\s+/g, ' ');
  const act = (x) => x.tagName === 'A' ? 'href=' + (x.getAttribute('href') || '') : ['popup=' + (x.getAttribute('aria-haspopup') || ''), ...[...x.attributes].filter((a) => a.name.startsWith('data-') && !/^data-(v|vqa|tip|sweep|svelte)/.test(a.name)).map((a) => (a.name === 'data-ap-prev' ? a.name : a.name + '=' + a.value)).sort()].join(' '); /* data-ap-prev is one prompt button's instance id, not what it does */
  const seen = new Map(); const out = [];
  for (const x of root.querySelectorAll('a[href], button, [role=button], [role=link]')) {
    if (!vis(x) || x.closest('li, tr, [role=row], [role=listitem], .card, .dcard, svg, canvas')) continue;
    const n = name(x); if (!n) continue;
    const k = n + ' | ' + act(x); if (seen.has(k)) { if (seen.get(k) !== true) { out.push({ cat: 'duplicate-control', el: x.tagName.toLowerCase(), msg: `two controls named "${n.slice(0, 60)}" do the same thing (${act(x).slice(0, 80)})` }); seen.set(k, true); } continue; }
    seen.set(k, x);
  }
  // R8-29 (RC63): one primary per container (a section, a card, a dialog, a drawer, a form or the header's actions): the
  // Plan drawer drew three filled "Change <service>" buttons, so no one of them was the next thing to do. A list's rows
  // each carry their own primary and are left out, as above.
  const CONT = 'section, [role=dialog], .dlg, .drawer, form, .ph-actions, .card, .dcard, aside';
  const prim = new Map();
  for (const x of root.querySelectorAll('.btn.primary, button.primary')) {
    if (!vis(x) || x.closest('li, tr, [role=row], [role=listitem], svg, canvas')) continue;
    const c = x.closest(CONT) || root; (prim.get(c) || prim.set(c, []).get(c)).push(name(x));
  }
  for (const [c, L] of prim) if (L.length > 1) out.push({ cat: 'duplicate-control', el: c.tagName.toLowerCase(), msg: `${L.length} primary actions in one ${c.matches('[role=dialog], .dlg') ? 'dialog' : c.matches('.drawer') ? 'drawer' : 'container'}: ${L.map((n) => `"${n.slice(0, 40)}"`).join(', ')}` });
  // R5-31 (RC63): an "Open <x>" link to the page it is drawn on is one more instruction that does nothing (Take ownership
  // offered "Open stripe" on stripe's page); the breadcrumb and the sidebar name the page and are not counted
  for (const m of await window.__vqaSelfLinks(root.querySelectorAll('a[href^="#/"]'), vis, name)) out.push({ cat: 'duplicate-control', el: 'a', msg: m });
  return out;
};
// <self-link> (maintainer, 2026-12-31: a query-only link passed as another view unproven): the "Open <x>" links among links that open the page
// they are drawn on. The page it is on: the same path, with nothing in the link's query the address does not hold already
// (drill and dp aside, as router.ts selfHref). A link to the same path that adds to the query (an offering's next level,
// ?lv=3; the cluster to approve, ?cl=ap-dev) opens another view only when following it visibly changes the page: follow
// (default: the address itself) goes there and back and answers the page's signature before and after (its main content,
// the modal on top and what is selected); one that changes nothing is a self-link too, never let through by its query.
window.__vqaSelfLinks = async function (links, vis, name, follow = window.__vqaFollowSig) {
  const qOf = (h) => { const q = new URLSearchParams(h.includes('?') ? h.slice(h.indexOf('?') + 1) : ''); q.delete('drill'); q.delete('dp'); return q; };
  const here = location.hash.split('?')[0], hq = qOf(location.hash);
  // every candidate is read before any is followed: going there and back draws the page again
  const cand = [...links].filter((x) => vis(x) && !x.closest('nav, .crumb, .dcrumb, .side')).map((x) => ({ n: name(x), h: x.getAttribute('href') || '' }))
    .filter(({ n, h }) => /^Open\b/.test(n) && h.split('?')[0] === here).map((c) => ({ ...c, adds: [...qOf(c.h)].some(([k, v]) => !hq.getAll(k).includes(v)) }));
  const out = [], same = new Map();
  for (const { n, h, adds } of cand) {
    if (adds && !same.has(h)) { const [a, b] = await follow(h); same.set(h, a === b); }
    if (!adds || same.get(h)) out.push(`"${n.slice(0, 60)}" opens the page it is on${adds ? ' (following it changes nothing on the page)' : ''}`);
  }
  return out;
};
// the page as a reader sees it: the main content, the modal on top and what is selected (relative times aside, which a
// live tick changes on its own)
window.__vqaPageSig = function () {
  const txt = (e) => (e?.innerText || '').replace(/\b\d+\s*(s|sec|second|min|minute|h|hour|d|day)s?\s+ago\b/g, '');
  const top = [...document.querySelectorAll('[role=dialog][aria-modal=true]')].filter((d) => d.checkVisibility()).pop();
  const sel = [...document.querySelectorAll('[aria-current]:not([aria-current=false]), [aria-selected=true], [aria-pressed=true], [aria-expanded=true]')].map((e) => (e.getAttribute('aria-label') || e.textContent || '').trim().slice(0, 40)).join('|');
  return [txt(document.querySelector('main')), txt(top), sel].join('\u0000');
};
window.__vqaFollowSig = async function (h) {
  const at = location.hash, a = window.__vqaPageSig();
  location.hash = h; await window.__settle(150, 2500); const b = window.__vqaPageSig();
  location.hash = at; await window.__settle(150, 2500);
  return [a, b];
};
// </self-link>

