type Messages = Record<string, string>

// English source strings are the keys. A missing key falls back to English.
// The order of KEYS matches the arrays of every language below.
const KEYS = [
  'GoAccess Stats',
  'Select a site',
  'Refresh',
  'Report updated at {time}',
  'No access logs found.',
  'goaccess was not found on the server',
  'Install goaccess on the server, then reload this page:',
  'Your goaccess version ({version}) is older than 1.4 and may fail.',
  'Unknown log.',
  'The log file is empty.',
  'goaccess is not installed.',
  'Report generation timed out. Raise the timeout in the plugin settings.',
  'goaccess failed. Check that the log format setting matches the nginx log format.',
  'Could not load the report.',
  'Could not load the log list.',
  'Total Requests',
  'Valid Requests',
  'Failed Requests',
  'Unique Visitors',
  'Requested Files',
  'Static Files',
  'Not Found',
  'Referrers',
  'Excluded Hits',
  'Log Size',
  'Bandwidth',
  'Log Parsing Time',
  'Unique Visitors per Day',
  'Status Codes',
  'Visit Time',
  'Operating Systems',
  'Browsers',
  'Hits',
  'Visitors',
  'Others',
  'No data',
  'Data',
  'Method',
  'Protocol',
  'Requested Files (URLs)',
  'Static Requests',
  'Not Found URLs (404s)',
  'Visitor Hostnames and IPs',
  'Referring Sites',
  'Referrer URLs',
  '1xx Informational',
  '2xx Success',
  '3xx Redirection',
  '4xx Client Errors',
  '5xx Server Errors',
] as const

const values: Record<string, string[]> = {
  zh_CN: [
    '访问统计', '选择站点', '刷新', '数据更新于 {time}', '未找到访问日志。',
    '服务器上未检测到 goaccess', '请在服务器上安装 goaccess，然后刷新本页：',
    '当前 goaccess 版本（{version}）低于 1.4，可能无法生成报表。',
    '未知的日志。', '日志文件为空。', 'goaccess 未安装。',
    '生成报表超时，请在插件设置中调大超时时间。',
    'goaccess 执行失败，请确认插件设置中的日志格式与 nginx 一致。',
    '无法加载报表。', '无法加载日志列表。',
    '总请求数', '有效请求', '失败请求', '独立访客', '请求文件数', '静态文件数', '未找到', '来源数',
    '已排除请求', '日志大小', '流量', '日志解析耗时',
    '每日独立访客', '状态码', '访问时段', '操作系统', '浏览器',
    '请求数', '访客数', '其他', '暂无数据', '数据', '方法', '协议',
    '请求的文件（URL）', '静态资源请求', '未找到的 URL（404）', '访客主机名与 IP', '来源站点', '来源 URL',
    '1xx 信息', '2xx 成功', '3xx 重定向', '4xx 客户端错误', '5xx 服务器错误',
  ],
  zh_TW: [
    '訪問統計', '選擇站點', '重新整理', '資料更新於 {time}', '找不到訪問日誌。',
    '伺服器上未偵測到 goaccess', '請在伺服器上安裝 goaccess，然後重新整理本頁：',
    '目前 goaccess 版本（{version}）低於 1.4，可能無法產生報表。',
    '未知的日誌。', '日誌檔案為空。', 'goaccess 未安裝。',
    '產生報表逾時，請在外掛設定中調大逾時時間。',
    'goaccess 執行失敗，請確認外掛設定中的日誌格式與 nginx 一致。',
    '無法載入報表。', '無法載入日誌列表。',
    '總請求數', '有效請求', '失敗請求', '不重複訪客', '請求檔案數', '靜態檔案數', '找不到', '來源數',
    '已排除請求', '日誌大小', '流量', '日誌解析耗時',
    '每日不重複訪客', '狀態碼', '訪問時段', '作業系統', '瀏覽器',
    '請求數', '訪客數', '其他', '暫無資料', '資料', '方法', '協定',
    '請求的檔案（URL）', '靜態資源請求', '找不到的 URL（404）', '訪客主機名稱與 IP', '來源網站', '來源 URL',
    '1xx 資訊', '2xx 成功', '3xx 重新導向', '4xx 用戶端錯誤', '5xx 伺服器錯誤',
  ],
  ja_JP: [
    'アクセス統計', 'サイトを選択', '更新', '更新日時: {time}', 'アクセスログが見つかりません。',
    'サーバーに goaccess が見つかりません', 'サーバーに goaccess をインストールしてから、このページを再読み込みしてください:',
    'goaccess のバージョン ({version}) が 1.4 より古いため、失敗する可能性があります。',
    '不明なログです。', 'ログファイルが空です。', 'goaccess がインストールされていません。',
    'レポートの生成がタイムアウトしました。プラグイン設定でタイムアウトを延ばしてください。',
    'goaccess が失敗しました。ログ形式の設定が nginx と一致しているか確認してください。',
    'レポートを読み込めません。', 'ログ一覧を読み込めません。',
    '総リクエスト', '有効なリクエスト', '失敗したリクエスト', 'ユニーク訪問者', 'リクエストされたファイル', '静的ファイル', '見つかりません', 'リファラー',
    '除外されたヒット', 'ログサイズ', '帯域幅', 'ログ解析時間',
    '日別ユニーク訪問者', 'ステータスコード', '訪問時間帯', 'OS', 'ブラウザ',
    'ヒット', '訪問者', 'その他', 'データなし', 'データ', 'メソッド', 'プロトコル',
    'リクエストされたファイル (URL)', '静的リクエスト', '見つからない URL (404)', '訪問者のホスト名と IP', '参照元サイト', '参照元 URL',
    '1xx 情報', '2xx 成功', '3xx リダイレクト', '4xx クライアントエラー', '5xx サーバーエラー',
  ],
  ko_KR: [
    '접속 통계', '사이트 선택', '새로 고침', '업데이트: {time}', '접속 로그가 없습니다.',
    '서버에서 goaccess를 찾을 수 없습니다', '서버에 goaccess를 설치한 후 이 페이지를 새로 고침하세요:',
    'goaccess 버전({version})이 1.4보다 낮아 실패할 수 있습니다.',
    '알 수 없는 로그입니다.', '로그 파일이 비어 있습니다.', 'goaccess가 설치되어 있지 않습니다.',
    '보고서 생성 시간이 초과되었습니다. 플러그인 설정에서 제한 시간을 늘리세요.',
    'goaccess 실행에 실패했습니다. 로그 형식 설정이 nginx와 일치하는지 확인하세요.',
    '보고서를 불러올 수 없습니다.', '로그 목록을 불러올 수 없습니다.',
    '전체 요청', '유효한 요청', '실패한 요청', '순 방문자', '요청된 파일', '정적 파일', '찾을 수 없음', '리퍼러',
    '제외된 요청', '로그 크기', '대역폭', '로그 분석 시간',
    '일별 순 방문자', '상태 코드', '방문 시간대', '운영체제', '브라우저',
    '요청', '방문자', '기타', '데이터 없음', '데이터', '메서드', '프로토콜',
    '요청된 파일 (URL)', '정적 요청', '찾을 수 없는 URL (404)', '방문자 호스트 이름 및 IP', '참조 사이트', '참조 URL',
    '1xx 정보', '2xx 성공', '3xx 리디렉션', '4xx 클라이언트 오류', '5xx 서버 오류',
  ],
  de_DE: [
    'Zugriffsstatistik', 'Website auswählen', 'Aktualisieren', 'Bericht aktualisiert um {time}', 'Keine Zugriffsprotokolle gefunden.',
    'goaccess wurde auf dem Server nicht gefunden', 'Installieren Sie goaccess auf dem Server und laden Sie diese Seite neu:',
    'Ihre goaccess-Version ({version}) ist älter als 1.4 und kann fehlschlagen.',
    'Unbekanntes Protokoll.', 'Die Protokolldatei ist leer.', 'goaccess ist nicht installiert.',
    'Zeitüberschreitung bei der Berichterstellung. Erhöhen Sie das Zeitlimit in den Plugin-Einstellungen.',
    'goaccess ist fehlgeschlagen. Prüfen Sie, ob das Protokollformat mit nginx übereinstimmt.',
    'Der Bericht konnte nicht geladen werden.', 'Die Protokollliste konnte nicht geladen werden.',
    'Anfragen gesamt', 'Gültige Anfragen', 'Fehlgeschlagene Anfragen', 'Eindeutige Besucher', 'Angefragte Dateien', 'Statische Dateien', 'Nicht gefunden', 'Verweise',
    'Ausgeschlossene Zugriffe', 'Protokollgröße', 'Bandbreite', 'Analysezeit',
    'Eindeutige Besucher pro Tag', 'Statuscodes', 'Besuchszeit', 'Betriebssysteme', 'Browser',
    'Zugriffe', 'Besucher', 'Sonstige', 'Keine Daten', 'Daten', 'Methode', 'Protokoll',
    'Angefragte Dateien (URLs)', 'Statische Anfragen', 'Nicht gefundene URLs (404)', 'Hostnamen und IPs der Besucher', 'Verweisende Websites', 'Verweis-URLs',
    '1xx Information', '2xx Erfolg', '3xx Umleitung', '4xx Client-Fehler', '5xx Server-Fehler',
  ],
  es: [
    'Estadísticas de acceso', 'Seleccione un sitio', 'Actualizar', 'Informe actualizado a las {time}', 'No se encontraron registros de acceso.',
    'No se encontró goaccess en el servidor', 'Instale goaccess en el servidor y recargue esta página:',
    'Su versión de goaccess ({version}) es anterior a 1.4 y puede fallar.',
    'Registro desconocido.', 'El archivo de registro está vacío.', 'goaccess no está instalado.',
    'Se agotó el tiempo al generar el informe. Aumente el tiempo límite en los ajustes del complemento.',
    'goaccess falló. Compruebe que el formato de registro coincide con el de nginx.',
    'No se pudo cargar el informe.', 'No se pudo cargar la lista de registros.',
    'Solicitudes totales', 'Solicitudes válidas', 'Solicitudes fallidas', 'Visitantes únicos', 'Archivos solicitados', 'Archivos estáticos', 'No encontrado', 'Referentes',
    'Solicitudes excluidas', 'Tamaño del registro', 'Ancho de banda', 'Tiempo de análisis',
    'Visitantes únicos por día', 'Códigos de estado', 'Hora de visita', 'Sistemas operativos', 'Navegadores',
    'Solicitudes', 'Visitantes', 'Otros', 'Sin datos', 'Datos', 'Método', 'Protocolo',
    'Archivos solicitados (URL)', 'Solicitudes estáticas', 'URL no encontradas (404)', 'Hosts e IP de visitantes', 'Sitios de referencia', 'URL de referencia',
    '1xx Informativo', '2xx Correcto', '3xx Redirección', '4xx Errores del cliente', '5xx Errores del servidor',
  ],
  fr_FR: [
    'Statistiques d’accès', 'Sélectionner un site', 'Actualiser', 'Rapport mis à jour à {time}', 'Aucun journal d’accès trouvé.',
    'goaccess est introuvable sur le serveur', 'Installez goaccess sur le serveur, puis rechargez cette page :',
    'Votre version de goaccess ({version}) est antérieure à 1.4 et peut échouer.',
    'Journal inconnu.', 'Le fichier journal est vide.', 'goaccess n’est pas installé.',
    'La génération du rapport a expiré. Augmentez le délai dans les paramètres du plugin.',
    'goaccess a échoué. Vérifiez que le format de journal correspond à celui de nginx.',
    'Impossible de charger le rapport.', 'Impossible de charger la liste des journaux.',
    'Requêtes totales', 'Requêtes valides', 'Requêtes en échec', 'Visiteurs uniques', 'Fichiers demandés', 'Fichiers statiques', 'Introuvables', 'Référents',
    'Requêtes exclues', 'Taille du journal', 'Bande passante', 'Temps d’analyse',
    'Visiteurs uniques par jour', 'Codes d’état', 'Heure de visite', 'Systèmes d’exploitation', 'Navigateurs',
    'Requêtes', 'Visiteurs', 'Autres', 'Aucune donnée', 'Données', 'Méthode', 'Protocole',
    'Fichiers demandés (URL)', 'Requêtes statiques', 'URL introuvables (404)', 'Hôtes et IP des visiteurs', 'Sites référents', 'URL référentes',
    '1xx Information', '2xx Succès', '3xx Redirection', '4xx Erreurs client', '5xx Erreurs serveur',
  ],
  ru_RU: [
    'Статистика доступа', 'Выберите сайт', 'Обновить', 'Отчёт обновлён в {time}', 'Журналы доступа не найдены.',
    'goaccess не найден на сервере', 'Установите goaccess на сервере и обновите эту страницу:',
    'Версия goaccess ({version}) старше 1.4, возможны ошибки.',
    'Неизвестный журнал.', 'Файл журнала пуст.', 'goaccess не установлен.',
    'Время формирования отчёта истекло. Увеличьте тайм-аут в настройках плагина.',
    'Ошибка goaccess. Проверьте, что формат журнала совпадает с форматом nginx.',
    'Не удалось загрузить отчёт.', 'Не удалось загрузить список журналов.',
    'Всего запросов', 'Корректные запросы', 'Ошибочные запросы', 'Уникальные посетители', 'Запрошенные файлы', 'Статические файлы', 'Не найдено', 'Источники',
    'Исключённые запросы', 'Размер журнала', 'Трафик', 'Время анализа',
    'Уникальные посетители по дням', 'Коды ответа', 'Время посещений', 'Операционные системы', 'Браузеры',
    'Запросы', 'Посетители', 'Прочие', 'Нет данных', 'Данные', 'Метод', 'Протокол',
    'Запрошенные файлы (URL)', 'Статические запросы', 'Ненайденные URL (404)', 'Хосты и IP посетителей', 'Ссылающиеся сайты', 'Ссылающиеся URL',
    '1xx Информация', '2xx Успех', '3xx Перенаправление', '4xx Ошибки клиента', '5xx Ошибки сервера',
  ],
}

function build(list: string[]): Messages {
  const out: Messages = {}
  KEYS.forEach((k, i) => {
    if (list[i]) out[k] = list[i]
  })
  return out
}

export const translations: Record<string, Messages> = Object.fromEntries(
  Object.entries(values).map(([locale, list]) => [locale, build(list)]),
)

/** Finds the message table for a host locale such as "zh_CN" or "zh-cn". */
export function tableFor(locale: string): Messages | undefined {
  const norm = locale.replace('-', '_').toLowerCase()
  const exact = Object.keys(translations).find(k => k.toLowerCase() === norm)
  if (exact) return translations[exact]
  const lang = norm.split('_')[0]
  const byLang = Object.keys(translations).find(k => k.toLowerCase().split('_')[0] === lang)
  return byLang ? translations[byLang] : undefined
}

export function format(text: string, params?: Record<string, string>): string {
  if (!params) return text
  return text.replace(/\{(\w+)\}/g, (_, k: string) => params[k] ?? '')
}

/** Every language must translate every key; checked by the typecheck build. */
export const missingTranslations = Object.entries(values)
  .filter(([, list]) => list.length !== KEYS.length)
  .map(([locale, list]) => `${locale}: ${list.length}/${KEYS.length}`)
