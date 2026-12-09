"""Fetches the demo's albums from Deezer into catalog.json. Run once; the website itself never asks Deezer for data, only for cover images."""
import json, os, time, urllib.parse, urllib.request

# artist | album | how much the demo listener likes it (1-10) | release year, where Deezer only knows the reissue
WANT = """Tame Impala|Currents|10
Tame Impala|The Slow Rush|5
Daft Punk|Random Access Memories|8
Daft Punk|Discovery|6
Frank Ocean|Blonde|8
Radiohead|In Rainbows|9
Radiohead|OK Computer|5
Fleetwood Mac|Rumours|8
The Strokes|Is This It|5
Arctic Monkeys|AM|7
Kendrick Lamar|GNX|6
Kendrick Lamar|DAMN.|5
Tyler, The Creator|IGOR|7
Tyler, The Creator|CHROMAKOPIA|5
Billie Eilish|HIT ME HARD AND SOFT|9
Charli xcx|BRAT|7
Beach House|Bloom|5
The xx|xx|4
Gorillaz|Demon Days|6
Gorillaz|Plastic Beach|3
Phoebe Bridgers|Punisher|5
Bon Iver|For Emma, Forever Ago|4
Sufjan Stevens|Carrie & Lowell|3
LCD Soundsystem|Sound of Silver|4
Massive Attack|Mezzanine|5
Portishead|Dummy|4
Air|Moon Safari|4
Khruangbin|Con Todo El Mundo|6
Jungle|Volcano|6
Little Simz|Sometimes I Might Be Introvert|4
Fontaines D.C.|Romance|6
Wet Leg|Wet Leg|3
Mitski|The Land Is Inhospitable and So Are We|4
Lana Del Rey|Norman Fucking Rockwell!|5
The Weeknd|After Hours|5
Dua Lipa|Future Nostalgia|5
Harry Styles|Harry's House|3
Clairo|Charm|5
Magdalena Bay|Imaginal Disk|6
Fred again..|USB|3
Caribou|Our Love|3
Four Tet|Rounds|2
David Bowie|The Rise and Fall of Ziggy Stardust|4|1972
Talking Heads|Remain in Light|4
The Cure|Disintegration|4|1989
Pink Floyd|The Dark Side of the Moon|5
Michael Jackson|Thriller|3|1982
Stevie Wonder|Songs in the Key of Life|4|1976
Marvin Gaye|What's Going On|3|1971
Amy Winehouse|Back To Black|4
Lauryn Hill|The Miseducation of Lauryn Hill|3|1998
Nirvana|Nevermind|3|1991
The Smiths|The Queen Is Dead|3|1986
Miles Davis|Kind Of Blue|3|1959"""

def get(path):
    with urllib.request.urlopen("https://api.deezer.com/" + path, timeout=20) as r:
        d = json.load(r)
    time.sleep(.15)  # Deezer allows 50 questions per 5 seconds
    return d

artists, albums = {}, []
for line in WANT.split("\n"):
    name, title, weight, *year = line.split("|")
    hits = get("search/album?limit=15&q=" + urllib.parse.quote(f'{name} {title}')).get("data", [])
    hits = [h for h in hits if h["artist"]["name"].lower() in (name.lower(), "ms. lauryn hill") and h["nb_tracks"] > 4 and h["title"].lower().startswith(title.lower())
            and not any(w in h["title"].lower() for w in ("live", "remix", "karaoke", "commentary")) and h["record_type"] == "album"]
    if not hits:
        print("MISSING", name, title)
        continue
    best = min(hits, key=lambda h: (h["title"].lower() != title.lower(), len(h["title"])))
    a = get(f"album/{best['id']}")
    artists.setdefault(a["artist"]["id"], {"name": name, "pic": best["artist"]["picture_big"].split("/artist/")[1].split("/")[0]})
    tracks = [[t["title_short"], t["duration"]] for t in a["tracks"]["data"]][:22]
    albums.append({"artist": list(artists).index(a["artist"]["id"]) + 1, "title": title, "cover": a["md5_image"], "year": int(year[0] if year else a["release_date"][:4]), "like": int(weight), "tracks": tracks})
    print(a["release_date"], name, "-", a["title"], len(tracks))
out = {"artists": list(artists.values()), "albums": albums}
json.dump(out, open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "catalog.json"), "w"), ensure_ascii=False, separators=(",", ":"))
