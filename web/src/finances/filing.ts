// What each place is mostly for: every brand the app draws, and the words a local one goes by (Luigi's Pizzeria, Oak Street Dental).
// The names are the app's own categories; a household that calls one something else is met by goesBy, below.

/** Each category's brands (logos.ts). Costco may be gas too: what a household files it as itself always goes before this. */
const brandsOf: Record<string, string> = {
  Groceries: `costco walmart walmartplus samsclub bjs kroger wholefoods traderjoes aldi publix safeway lidl tesco instacart shipt gopuff heb wegmans foodlion winndixie sprouts meijer albertsons giant
    stopandshop sedanos frescoymas thefreshmarket harristeeter gianteagle shoprite hyvee winco ralphs vons kingsoopers hmart thrivemarket butcherbox seveneleven cocacola nespresso keurig
    hellofresh factor blueapron homechef greenchef cookunity`,
  Alcohol: 'totalwine abcfinewine',
  Gas: `shell chevron exxon bp mobil texaco sunoco citgo speedway marathon conoco phillips66 valero murphyusa caseys wawa sheetz circlek racetrac quiktrip bucees pilotflyingj lovestravel
    chargepoint electrifyamerica evgo`,
  'Eating out': `starbucks mcdonalds chipotle tacobell burgerking kfc wendys subway dunkin chickfila pizzahut dominos panerabread doordash grubhub postmates ubereats peetscoffee papajohns littlecaesars popeyes
    raisingcanes zaxbys bojangles fiveguys shakeshack whataburger culvers innout sonic arbys jerseymikes jimmyjohns olivegarden texasroadhouse crackerbarrel ihop dennys applebees chilis buffalowildwings
    outback cheesecakefactory crumbl krispykreme timhortons dairyqueen baskinrobbins benandjerrys sweetgreen pandaexpress wingstop firehousesubs pollotropical tropicalsmoothie smoothieking coldstone
    dutchbros pfchangs redlobster longhorn tgifridays redrobin bonefishgrill carrabbas cavagrill qdoba moessouthwest deltaco carlsjr hardees jackinthebox steaknshake elpolloloco potbelly papamurphys
    marcospizza modpizza insomniacookies nothingbundtcakes auntieannes cinnabon`,
  Shopping: `amazon target ebay etsy bestbuy ikea kohls macys nordstrom gap oldnavy uniqlo hm zara wayfair sephora nike adidas dollargeneral dollartree familydollar fivebelow barnesandnoble booksamillion
    thriftbooks kobo sears bloomingdales saks neimanmarcus dillards belk anntaylor harleydavidson jared overstock hsn lanebryant torrid brooksbrothers sweetwater raymour eddiebauer talbots chicos coach fingerhut boscovs vonmaur jcpenney tjmaxx marshalls homegoods ross burlington lululemon shein temu victoriassecret bathandbodyworks ulta dickssportinggoods academysports rei hobbylobby michaels joann staples
    officedepot underarmour puma newbalance aliexpress alibaba newegg samsung sony dell hp bose sonos logitech razer corsair ubiquiti dji stockx northface americaneagle microcenter williamssonoma anker
    gopro skechers vans mercari bedbathbeyond crateandbarrel westelm potterybarn ashleyfurniture roomstogo cityfurniture lazboy mattressfirm containerstore bhphoto abercrombie bananarepublic jcrew levis
    hollister forever21 urbanoutfitters menswearhouse dsw footlocker famousfootwear crocs birkenstock patagoniaclothing michaelkors katespade tiffany zales kayjewelers bassproshops cabelas westmarine
    guitarcenter hottopic buildabear biglots ollies qvc poshmark depop offerup fanatics funko hasbro mattel lego pokemon sallybeauty yankeecandle partycity spirithalloween shutterfly vistaprint
    stitchfix renttherunway ipsy dollarshaveclub drsquatch manscaped allbirds bombas skims fabletics gymshark vuori athleta aloyoga goodwill craigslist garmin fitbit trezor`,
  Shipping: 'fedex ups usps dhl',
  Repairs: 'thehomedepot lowes acehardware harborfreight menards tractorsupply truevalue northerntool sherwinwilliams flooranddecor homeadvisor thumbtack taskrabbit rotorooter servpro homeserve americanhomeshield',
  Home: 'terminix orkin rentokil trugreen trulynolen zillow culligan readyrefresh zephyrhills ecobee cubesmart publicstorage extraspace anylist homey',
  'Home security': 'adt simplisafe vivint brinkshome arlo ring wyze',
  'Mortgage or rent': 'rocketmortgage mrcooper freedommortgage pennymac loandepot newrez',
  Health: `cvs walgreens riteaid goodrx zocdoc betterhelp questdiagnostics labcorp warbyparker lenscrafters aetna cigna unitedhealthcare kaiser humana bluecross anthem floridablue ambetter deltadental`,
  'Personal care': 'greatclips supercuts sportclips haircuttery massageenvy europeanwax',
  Fitness: `planetfitness peloton strava alltrails goldsgym 24hourfitness lifetimefitness clubpilates applefitness weightwatchers noom myfitnesspal oura whoop lafitness anytimefitness equinox crunch
    orangetheory ymca f45 purebarre youfit`,
  Pets: 'chewy petco petsmart petland petmeds banfield vcahospitals trupanion healthypaws petsupermarket barkbox',
  Phone: 'verizon tmobile atandt mintmobile visiblebyverizon googlefi usmobile boostmobile cricketwireless straighttalk tracfone consumercellular vonage',
  Internet: 'xfinity spectrum cox optimum googlefiber starlink frontier centurylink breezeline',
  Electric: 'dukeenergy pge coned fpl nationalgrid xcelenergy dominionenergy georgiapower comed southerncaledison entergy tecoenergy sunrun',
  Trash: 'wastemanagement republicservices',
  'Car insurance': 'geico progressive statefarm allstate libertymutual nationwide farmers travelers mercuryinsurance erieinsurance',
  Insurance: 'lemonade metlife prudential aflac thehartford',
  Car: `carvana carmax gmfinancial toyota honda tesla ford subaru mazda hyundai kia nissan chevrolet jeep bmw audi volkswagen volvo autozone oreilly advanceauto napa jiffylube sunpass ezpass firestone goodyear
    discounttire pepboys tireskingdom meineke valvoline mistercarwash aaaclub`,
  Travel: `delta unitedairlines americanairlines southwestairlines jetblue marriott hilton airbnb expedia bookingdotcom bookingcom hotelsdotcom hotelscom uber lyft tripadvisor britishairways lufthansa aircanada
    emirates avianca copaairlines royalcaribbean thriftycar costacruises flixbus sixt bestwestern kayak agoda breezeairways hawaiianairlines princesscruises hollandamerica virginvoyages cunard brightline
    amtrak greyhound alamorent nationalcar dollarcar zipcar wyndham choicehotels motel6 laquinta hamptoninn fourseasons hardrock priceline travelocity latamairlines aveloair turo hertz enterprise avis
    budgetrentacar uhaul spiritairlines alaskaairlines allegiant carnival norwegiancruise celebritycruises msccruises hyatt ihg holidayinn vrbo limescooter`,
  Entertainment: `fandango regal ticketmaster seatgeek eventbrite stubhub cinepolis cinemark davebusters topgolf chuckecheese disney universalorlando seaworld buschgardens sixflags livenation vividseats draftkings
    fanduel ufc nba mlb nhl nfl`,
  Gaming: 'steam playstation xboxgamepass nintendo nintendoswitch epicgames ea ubisoft roblox gamestop discord applearcade geforcenow riotgames rockstargames activision blizzard humblebundle gog',
  'Kids and school': 'kindercare brighthorizons kumon carecom chegg coursera udemy skillshare khanacademy quizlet edx pluralsight',
  'Gifts and giving': 'gofundme salvationarmy stjude unicef kofi buymeacoffee kickstarter',
  'Streaming and music': `netflix spotify youtube youtubetv youtubemusic max paramountplus disneyplus hulu peacock amazonprimevideo appletv applemusic audible crunchyroll fubotv tidal pandora deezer amazonmusic plex
    twitch hbo showtime starz tubi siriusxm slingtv amc mubi nebula soundcloud espnplus discoveryplus mgmplus amcplus britbox shudder criterion curiositystream dropout viki hidive qobuz iheart everand
    directv philo kindle dazn tunein dcuniverse pocketcasts trakt torbox realdebrid blinkist`,
  'News and reading': `patreon thenewyorktimes medium substack thewashingtonpost applenews wallstreetjournal theathletic economist bloomberg theatlantic npr pbs feedly`,
  'Software and apps': `duolingo microsoft365 1password chatgpt claude proton ynab appstore bitwarden github docker notion perplexity obsidian lastpass dashlane cursor midjourney monarch masterclass babbel
    rosettastone brilliant figma googleplay zoom grammarly headspace calm evernote todoist adobe canva googleworkspace linkedin slack adobeacrobat raindrop autocad autodesk autodeskmaya sketchup teamviewer
    sibeliusprotools loom postman ottertranscripts adobephotoshop adobeillustrator adobeindesign adobepremiere adobeaftereffects solidworks adobelightroom adobeaudition parallelsdesktop camtasia cleanmymac
    lucidchart sibelius harperwriting quickbooks intuit xero freshbooks turbotax hrblock freetaxusa taxact norton mcafee malwarebytes kaspersky bitdefender calendly trello atlassian miro replit suno
    elevenlabs setapp unraid docusign asana airtable gitlab jetbrains grok onlyoffice microsoftword microsoftexcel microsoftpowerpoint microsoftoutlook tinder bumble rocketmoney legalzoom lifelock runwayml
    mondaycom ancestry life360 appleone plantoeat facebook instagram meta snapchat reddit pinterest whatsapp telegram threads tiktok xcorp google googlehome amazonprime datadog expressvpn surfshark
    privateinternetaccess equifax experian transunion creditkarma`,
  'Cloud and homelab': `icloud googleone dropbox backblaze nordvpn tailscale cloudflare hetzner digitalocean namecheap porkbun mullvad synology protonvpn googlecloud aws box nextdns hey squarespace wix godaddy wordpress
    vercel netlify vultr ovh wasabi shopify ngrok pushbullet wetransfer changedetection uptimerobot onedrive newshosting papertrail`,
  Taxes: 'irs',
};

/** Brands that say nothing of what the money was for: banks, cards, brokers and ways to pay; free software; and names on a shirt. */
const sayNothing = new Set(`marvel waze yelp freecad blender gimp krita inkscape kdenlive audacity languagetool joplin rustdesk obsstudio drawio penpot musescore ardour bruno vlcplayer librecad sweethome3d
  scribus darktable utmapp pearcleaner buzztranscribe libreoffice ghostfolio fiverr upwork equitable klarna square stripe afterpay applepay googlepay zelle westernunion moneygram remitly xoom brinks citynational
  bankunited amerant spacecoast seacoastbank comenity`.split(/\s+/));

/** A brand's category by the app's own name, or none. */
export const filedAs: Record<string, string> = Object.fromEntries(Object.entries(brandsOf).flatMap(([c, l]) => l.trim().split(/\s+/).map((b) => [b, c])));

/** Whether a brand is left for the household on purpose (checked by app/preview/filing.mjs: every other brand has a category). */
export const leftOut = (brand: string, kind?: string): boolean => sayNothing.has(brand) || kind === 'bank' || kind === 'card' || kind === 'investment';

/** What local places call themselves. Two words together say more than one ("hot dog" is no dog, "body shop" no shop), so those are
 *  read first; then the first line with a word in the name. */
const wordsOf: [string, string][] = [
  ['Pets', 'vet|vets|veterinary|veterinarian|pet|pets|kennel|dog|puppy|animal hospital|animal clinic|pet hospital|dog grooming|pet insurance|dog park|pet store|pet shop'],
  ['Personal care', 'salon|barber|barbershop|hair|haircut|haircuts|nails|spa|lash|lashes|brow|brows|waxing|massage|tanning|cosmetics|beauty|cleaners|laundromat|laundry|nail bar|brow bar|blow dry bar|barber shop|dry cleaning|dry cleaners'],
  ['Health', 'dental|dentist|dentistry|orthodontics|orthodontist|optical|optometry|optometrist|eyecare|clinic|medical|hospital|doctor|pharmacy|chiropractic|chiropractor|pediatrics|dermatology|radiology|cardiology|therapy|therapist|counseling|psychology|prescription|prescriptions|physicians|health|urgent care|eye care|health insurance|dental insurance|vision insurance|vision center|surgery center|physical therapy'],
  ['Fitness', 'gym|fitness|yoga|pilates|crossfit|karate|taekwondo|boxing|climbing|workout|martial arts|jiu jitsu|tennis club|swim club'],
  ['Eating out', 'restaurant|restaurants|restaurante|ristorante|trattoria|osteria|grill|grille|pizza|pizzas|pizzeria|taqueria|taco|tacos|burrito|burritos|sushi|ramen|pho|thai|bbq|barbecue|barbeque|smokehouse|diner|cafe|cafeteria|cafecito|coffee|espresso|roasters|bakery|panaderia|bistro|brasserie|cantina|burger|burgers|steakhouse|steak|wings|noodle|noodles|kitchen|deli|delicatessen|bagel|bagels|donut|donuts|doughnut|doughnuts|gelato|creamery|yogurt|smoothie|smoothies|juice|boba|pub|gastropub|tavern|brewery|brewing|brewpub|taproom|bar|lounge|eatery|gyro|gyros|kebab|kabob|shawarma|falafel|curry|hibachi|teriyaki|poke|seafood|empanada|empanadas|arepa|arepas|ceviche|churrascaria|sandwich|sandwiches|subs|chicken|buffet|catering|breakfast|brunch|lunch|dinner|takeout|restaurant week|cuisine|dining|snack|snacks|vending|ice cream|hot dog|hot dogs|hot pot|dim sum|food truck|food court|coffee shop|sandwich shop|donut shop|sub shop|boston market|tea house|wine bar|snack bar|juice bar|eating out|dining out|cuban cafe'],
  ['Alcohol', 'liquor|liquors|wine|winery|spirits|beer|liquor store|wine shop'],
  ['Groceries', 'grocery|groceries|grocer|grocers|supermarket|supermarkets|supermercado|mercado|market|foods|produce|butcher|carniceria|bodega|meats|amazon fresh|hello fresh|meal kit|farmers market|food mart|meat market|fish market|farm stand'],
  ['Car', 'tire|tires|automotive|parking|mechanic|collision|toll|tolls|towing|dmv|transmission|brakes|muffler|car|car wash|carwash|oil change|auto repair|auto parts|auto body|auto care|auto glass|auto shop|body shop|parking garage|car repair|car payment|tag agency|quick lube'],
  ['Car insurance', 'car insurance|auto insurance|vehicle insurance'],
  ['Travel', 'hotel|hotels|motel|inn|resort|hostel|lodge|suites|airline|airlines|airways|airport|flight|flights|cruise|cruises|taxi|cab|transit|train|railway|ferry|bus|shuttle|travel|vacation|luggage|car rental|rental car|rent a car|bed and breakfast'],
  ['Kids and school', 'daycare|childcare|preschool|kindergarten|school|schools|tuition|university|college|montessori|tutoring|tutor|babysitter|babysitting|nanny|child care|day care|summer camp|after school|dance studio|swim school|music lessons|swim lessons'],
  ['Repairs', 'hardware|plumbing|plumber|roofing|hvac|electrician|handyman|landscaping|lumber|flooring|painting|paint|locksmith|fence|fencing|gutters|remodeling|construction|contractor|appliance repair|home improvement|air conditioning|kitchen and bath|garage door|garage doors|home repair'],
  ['Home', 'lawn|pest|exterminator|nursery|pool|cleaning|maid|maids|storage|garden center|pest control|lawn care|pool service|home insurance|homeowners insurance|renters insurance|house cleaning|property tax|self storage'],
  ['Mortgage or rent', 'rent|mortgage|hoa|condo|apartment|apartments|homeowners association|property management'],
  ['Electric', 'electric|electricity|power|energy|solar'],
  ['Water', 'water|sewer|sewage|water and sewer|water bill|water utility'],
  ['Internet', 'internet|wifi|broadband|fiber'],
  ['Phone', 'phone|wireless|cellular|phone bill|cell phone'],
  ['Trash', 'trash|garbage|recycling|waste|waste management'],
  ['Utilities', 'utility|utilities|natural gas|city gas|gas company|gas bill|gas utility|propane|peoples gas'],
  ['Gas', 'gas|gasoline|fuel|petrol|petroleum|gas station|travel center|truck stop'],
  ['Entertainment', 'cinema|cinemas|theater|theatre|theaters|movie|movies|concert|tickets|museum|zoo|aquarium|bowling|arcade|golf|karaoke|comedy|casino|festival|amphitheater|stadium|skating|trampoline|entertainment|theme park|state park|national park|water park|escape room|mini golf|movie theater|amusement park|botanical garden'],
  ['Gifts and giving', 'church|ministries|charity|donation|donations|foundation|parish|tithe|temple|synagogue|mosque|florist|flowers|gift|gifts|birthday gift|gift shop|flower shop|red cross|food bank'],
  ['Taxes', 'taxes|tax|irs|tax collector|income tax'],
  ['Fees and interest', 'fee|fees|overdraft|late fee|atm fee|interest charge|finance charge'],
  ['Cash', 'atm|atm withdrawal|cash withdrawal'],
  ['Insurance', 'insurance|life insurance|umbrella insurance'],
  ['Shipping', 'postage|shipping|post office|ups store'],
  ['Gaming', 'gaming|video game|video games|game store'],
  ['News and reading', 'newspaper|magazine|news'],
  ['Streaming and music', 'streaming|music|radio|podcast|audiobooks|cable tv'],
  ['Software and apps', 'software|app|apps|antivirus|password manager'],
  ['Cloud and homelab', 'hosting|vpn|vps|seedbox|domain|cloud|cloud storage|web hosting'],
  ['Shopping', 'store|shop|boutique|mall|outlet|outlets|clothing|clothes|apparel|shoes|jewelry|jewelers|bookstore|books|furniture|mattress|electronics|toys|thrift|smoke|vape|vapes|pawn|antiques|fabric|crafts|dollar|flea market|smoke shop|thrift store|sporting goods|department store|toy store|book store|shoe store'],
];

/** Lower case, accents off, an 's dropped with its apostrophe, letters and digits: "Café Luigi's" is " cafe luigis ". */
const flat = (s: string) => ' ' + s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/['’]/g, '').replace(/&/g, ' and ').replace(/[^a-z0-9]+/g, ' ').trim() + ' ';

const pairs: [string, string][] = [], singles = new Map<string, number>();
wordsOf.forEach(([c, list], i) => list.split('|').forEach((w) => { if (w.includes(' ')) pairs.push([w, c]); else if (!singles.has(w)) singles.set(w, i); }));
pairs.sort((a, b) => b[0].length - a[0].length);

/** The category a name's own words say, or none. */
export function wordsFiled(name: string): string | undefined {
  const s = flat(name);
  const pair = pairs.find(([w]) => s.includes(' ' + w + ' '));
  if (pair) return pair[1];
  let best = Infinity;
  for (const w of s.trim().split(' ')) best = Math.min(best, singles.get(w) ?? Infinity);
  return best < Infinity ? wordsOf[best][0] : undefined;
}

/** Shops that sell a bit of everything, or are named as a person is: a word beside the name says more (Costco Gas, Walmart Pharmacy, Michael's Pizza). */
const mixed = new Set(['Travel', 'Groceries', 'Shopping', 'Entertainment']);
const says = new Set(['Gas', 'Eating out', 'Health', 'Car', 'Groceries', 'Pets', 'Personal care', 'Kids and school']);

/** What a payee is for, by the app's own name: its brand's, unless its words say otherwise; none when neither says. */
export function filedFor(brand: string | undefined, payee: string, amount: number): string | undefined {
  const word = wordsFiled(payee), by = brand && filedAs[brand];
  // Apple by itself is an app or a plan when it is little, and a thing bought when it isn't; its card and its savings are neither.
  if (brand === 'apple') return / (card|cash|savings|pay|payment) /.test(flat(payee)) ? undefined : Math.abs(amount) < 60 ? 'Software and apps' : 'Shopping';
  return by && !(mixed.has(by) && word && says.has(word)) ? by : word || by;
}

/** What else a household may call each, likeliest first, then where it goes when nothing it keeps is that. */
const goesBy: Record<string, string[]> = {
  Groceries: ['Grocery', 'Supermarket', 'Food and groceries', 'Food'],
  Alcohol: ['Alcohol and bars', 'Groceries', 'Food'],
  'Eating out': ['Restaurants', 'Restaurant', 'Dining out', 'Dining', 'Restaurants and bars', 'Food and dining', 'Takeout', 'Food'],
  Gas: ['Fuel', 'Gas and fuel', 'Gasoline', 'Car', 'Auto', 'Transportation'],
  Car: ['Auto', 'Vehicle', 'Auto and transport', 'Transportation'],
  'Car insurance': ['Auto insurance', 'Insurance', 'Car', 'Auto'],
  Insurance: ['Other'],
  Shopping: ['General shopping', 'Clothing', 'Other'],
  Shipping: ['Shopping', 'Other'],
  Repairs: ['Home repairs', 'Home improvement', 'Maintenance', 'Home', 'House', 'Shopping'],
  Home: ['House', 'Housing', 'Household'],
  'Home security': ['Home', 'House', 'Subscriptions'],
  'Mortgage or rent': ['Rent', 'Mortgage', 'Rent or mortgage', 'Housing', 'Home', 'House'],
  Electric: ['Electricity', 'Power', 'Utilities', 'Bills'],
  Water: ['Water and sewer', 'Utilities', 'Bills'],
  Trash: ['Garbage', 'Utilities', 'Bills'],
  Utilities: ['Bills', 'Home'],
  Internet: ['Internet and cable', 'Utilities', 'Bills'],
  Phone: ['Cell phone', 'Phones', 'Utilities', 'Bills'],
  Health: ['Medical', 'Healthcare', 'Health and fitness', 'Health and wellness'],
  Fitness: ['Gym', 'Health and fitness', 'Health'],
  'Personal care': ['Personal', 'Beauty', 'Self care', 'Health', 'Shopping'],
  Pets: ['Pet', 'Pet care', 'Shopping', 'Other'],
  Travel: ['Travel and vacation', 'Vacation', 'Vacations', 'Trips', 'Transportation'],
  Entertainment: ['Fun', 'Fun money', 'Going out', 'Other'],
  Gaming: ['Games', 'Video games', 'Video gaming', 'Shopping'],
  'Kids and school': ['Kids', 'Education', 'School', 'Children', 'Childcare'],
  'Gifts and giving': ['Gifts', 'Gifts and donations', 'Donations', 'Giving', 'Charity'],
  'Streaming and music': ['Streaming', 'Entertainment', 'Subscriptions'],
  'News and reading': ['News', 'Subscriptions'],
  'Software and apps': ['Software', 'Apps', 'Subscriptions'],
  'Cloud and homelab': ['Cloud', 'Homelab', 'Subscriptions'],
  Taxes: ['Tax', 'Fees and interest', 'Other'],
  'Fees and interest': ['Fees', 'Bank fees', 'Financial', 'Other'],
  Cash: ['Cash and ATM', 'Other'],
};

/** The household's own category for one of the app's: by its name, one that says the same in other words ("Restaurants & coffee"), then by what else it goes by. Without last, never Other. */
export function kept(want: string, have: finance.Category[], last = true): string | undefined {
  const spending = have.filter((c) => !c.income && (last || c.name.toLowerCase() !== 'other')), key = (s: string) => flat(s).trim();
  const exact = (n: string) => spending.find((c) => key(c.name) === key(n))?.name;
  const alike = goesBy[want] || [];
  return exact(want) || spending.find((c) => c.parent && wordsFiled(c.name) === want)?.name || spending.find((c) => wordsFiled(c.name) === want)?.name || alike.map(exact).find(Boolean);
}
