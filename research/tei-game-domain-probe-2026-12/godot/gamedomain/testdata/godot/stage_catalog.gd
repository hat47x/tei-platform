class_name StageCatalog
extends RefCounted
## Immutable scene tokens keep the canonical V1 Case ID unchanged. Non-Ring
## replay headers also bind the exact geometry descriptor by a SHA-256 digest.

const BearContext = preload("res://controllers/bear/ethology/encounter_context.gd")

const Terrain = preload("res://core/scenario/stage_terrain.gd")
const Spawn = preload("res://core/scenario/stage_spawn.gd")
const Atmosphere = preload("res://core/scenario/stage_atmosphere.gd")

const IDS: Array[StringName] = [&"ring", &"forest.v1", &"rural_edge.v1", &"town.v1", &"forest.v2", &"town.v2", &"forest.v3", &"town.v3", &"rural_edge.v2", &"forest.v4", &"rural_edge.v3", &"town.v4", &"forest.v5", &"forest.v6", &"rural_edge.v4", &"town.v5", &"forest.v7", &"forest.v8", &"forest.v9", &"forest.v10"]

# forest.v1 scatter + perimeter trees, frozen as literals. They were once computed with
# sin/cos, whose last-bit results differ between platform libm builds (Windows vs
# glibc), which changed the layout hash. Values are the Linux-generated ones (15 significant digits, as the
# hash sees them) that every
# saved forest.v1 contract, Case and replay header binds; do not regenerate.
const FOREST_V1_SCATTER: Array = [
	[-69.9091796955429, -82.7051315451457, 0.424641926672252, 7.56054686963807],
	[-74.0035336966882, -61.4644791096008, 0.62462505560851, 10.1690224644588],
	[-73.6022983115304, -36.1224520111649, 0.604117469255997, 9.90153220768692],
	[-69.1560228986066, -13.0031335815244, 0.463136607404554, 8.06265140092897],
	[-65.9975369994618, -0.99823727983175, 0.624570331138621, 10.1683086670255],
	[-73.1024436339746, 30.9992165432385, 0.578569341292035, 9.56829575598306],
	[-73.5083313132513, 44.335834898333, 0.599314711566177, 9.83888754216753],
	[-72.225247223971, 66.4183109273161, 0.533734858114071, 8.98349814931397],
	[-52.8650866781823, -79.8364566522735, 0.464215541329318, 8.07672445212154],
	[-56.3481343046171, -62.9951040665732, 0.642237975569319, 10.3987562030781],
	[-54.9486386802664, -40.2403680806459, 0.570708199213618, 9.46575912017762],
	[-50.2381009218095, -14.8334039845685, 0.510052619551958, 8.67459938546032],
	[-48.5245727943568, 0.799278302654002, 0.597632946066208, 9.8169514704288],
	[-55.7229755526792, 29.2345966116432, 0.610285417136937, 9.98198370178613],
	[-54.8311221938625, 48.4183109273161, 0.564701801019641, 9.38741479590837],
	[-53.3454349175173, 69.537233907251, 0.488766673561993, 8.39695661167817],
	[-35.0712970564625, -82.857960953144, 0.569689261558586, 9.45246862902503],
	[-33.6451591094257, -58.9021522464554, 0.642580756629352, 10.4032272603828],
	[-37.1090952743915, -33.8783433444622, 0.465535130419991, 8.09393648373901],
	[-41.5734331174962, -13.7338994613871, 0.602642137116475, 9.8822887449975],
	[-39.6157625930997, -0.242851373923026, 0.502583421425098, 8.57717506206649],
	[-33.514841842042, 30.2192697936625, 0.649241416962297, 10.4901054386387],
	[-37.2598789226941, 42.4443486905766, 0.457828410617859, 7.9934140515373],
	[-38.9450778466291, 63.5393059563308, 0.468303978827708, 8.13005189775271],
	[38.0022335186552, -73.2246317797635, 0.52210806460207, 8.83184432089656],
	[42.7476882005814, -54.6984164587796, 0.560437396918605, 9.33179213372093],
	[44.4077491160902, -40.0807341827357, 0.645284954822386, 10.4384994107268],
	[41.118324990378, -22.9998041319732, 0.477158832841545, 8.24554999358537],
	[35.5027355030215, 8.99921654323846, 0.649860185401125, 10.498176331319],
	[41.4193427789993, 21.0017627201683, 0.492544186482187, 8.44622851933288],
	[44.3743089414021, 49.8487516713266, 0.643575790338331, 10.4162059609348],
	[43.6787976294852, 63.795204753819, 0.60802743439591, 9.95253175299013],
	[51.8828627949662, -80.664165101667, 0.579320346035062, 9.57809147002255],
	[50.7162050154367, -62.9499624830022, 0.638949521433238, 10.3558633230422],
	[54.3598435203201, -39.375816690258, 0.452719108961415, 7.92677098645323],
	[58.7223171577773, -14.1729297402733, 0.610251765841951, 9.98154477185154],
	[56.3757826443015, 0.144598885120774, 0.49031777959763, 8.41718842953431],
	[50.5013710917223, 29.8834299101082, 0.649929921978636, 10.4990859388518],
	[54.5119569085363, 47.5079285184831, 0.44494442467481, 7.82536206097579],
	[56.1922526938786, 69.0709048526328, 0.480937359909348, 8.29483512925237],
	[70.8046906602974, -73.1991485667482, 0.481093588473687, 8.29687289313505],
	[67.5768946914693, -57.3163139089608, 0.64606982688046, 10.4487368723538],
	[69.31582731443, -42.242851373923, 0.557191048373575, 9.28944845704664],
	[74.068831792521, -22.1465491643158, 0.525740291617739, 8.87922119501398],
	[75.2502031773953, 8.12165665553779, 0.586121495733539, 9.66680211826355],
	[68.0971787116988, 21.9035587735427, 0.619477532513174, 10.1018808588675],
	[69.4404286081747, 51.6423566036954, 0.550822537804402, 9.20638092788351],
	[70.9818856754432, 66.6708269131538, 0.472036954366237, 8.17874288303787],
	[0.0, 115.0, 0.65, 11.0],
	[13.6895898382243, 122.526371606784, 0.65, 11.0],
	[24.9078128644462, 126.117060287835, 0.65, 11.0],
	[33.4122930645195, 124.12032838471, 0.65, 11.0],
	[41.6084035809264, 116.390216299908, 0.65, 11.0],
	[52.7218319642147, 104.295135097136, 0.65, 11.0],
	[68.0285340625422, 90.1735377427378, 0.65, 11.0],
	[85.2602864267877, 76.4598215382194, 0.65, 11.0],
	[99.5581264167965, 64.8269141532542, 0.65, 11.0],
	[106.531614911334, 55.6758040333645, 0.65, 11.0],
	[105.385717260432, 48.1549204436297, 0.65, 11.0],
	[99.8700741905184, 40.6749169943023, 0.65, 11.0],
	[96.1984698436465, 31.6859298861012, 0.65, 11.0],
	[99.1551381668666, 20.3850478672729, 0.65, 11.0],
	[108.917817539309, 7.06062320672267, 0.65, 11.0],
	[120.744867646449, -7.06062320672263, 0.65, 11.0],
	[127.814962017684, -20.3850478672729, 0.65, 11.0],
	[125.418028435775, -31.6859298861012, 0.65, 11.0],
	[113.794571367344, -40.6749169943022, 0.65, 11.0],
	[97.8220529621535, -48.1549204436297, 0.65, 11.0],
	[83.8368546647513, -55.6758040333645, 0.65, 11.0],
	[75.7391462625599, -64.8269141532542, 0.65, 11.0],
	[72.9105891094997, -76.4598215382193, 0.65, 11.0],
	[71.1615354320238, -90.1735377427378, 0.65, 11.0],
	[65.8555551865003, -104.295135097136, 0.65, 11.0],
	[54.9660897779344, -116.390216299908, 0.65, 11.0],
	[40.0270588667558, -124.12032838471, 0.65, 11.0],
	[24.5353883840894, -126.117060287835, 0.65, 11.0],
	[11.1777843992823, -122.526371606784, 0.65, 11.0],
	[1.21240033115588e-14, -115.0, 0.65, 11.0],
	[-11.1777843992823, -106.125358538719, 0.65, 11.0],
	[-24.5353883840893, -98.5056675254851, 0.65, 11.0],
	[-40.0270588667558, -93.8399009873342, 0.65, 11.0],
	[-54.9660897779344, -92.3521302244117, 0.65, 11.0],
	[-65.8555551865003, -92.7820154214092, 0.65, 11.0],
	[-71.1615354320238, -92.9278673695603, 0.65, 11.0],
	[-72.9105891094997, -90.5191416041007, 0.65, 11.0],
	[-75.7391462625599, -84.0719313465662, 0.65, 11.0],
	[-83.8368546647513, -73.3972209999835, 0.65, 11.0],
	[-97.8220529621533, -59.5790209173221, 0.65, 11.0],
	[-113.794571367344, -44.4568587338781, 0.65, 11.0],
	[-125.418028435775, -29.8455879756197, 0.65, 11.0],
	[-127.814962017684, -16.8248113398629, 0.65, 11.0],
	[-120.744867646449, -5.39132576792341, 0.65, 11.0],
	[-108.917817539309, 5.39132576792329, 0.65, 11.0],
	[-99.1551381668666, 16.8248113398629, 0.65, 11.0],
	[-96.1984698436465, 29.8455879756195, 0.65, 11.0],
	[-99.8700741905184, 44.456858733878, 0.65, 11.0],
	[-105.385717260432, 59.579020917322, 0.65, 11.0],
	[-106.531614911334, 73.3972209999835, 0.65, 11.0],
	[-99.5581264167965, 84.0719313465662, 0.65, 11.0],
	[-85.2602864267877, 90.5191416041007, 0.65, 11.0],
	[-68.0285340625421, 92.9278673695602, 0.65, 11.0],
	[-52.7218319642147, 92.7820154214092, 0.65, 11.0],
	[-41.6084035809264, 92.3521302244117, 0.65, 11.0],
	[-33.4122930645195, 93.8399009873342, 0.65, 11.0],
	[-24.9078128644462, 98.5056675254851, 0.65, 11.0],
	[-13.6895898382244, 106.125358538719, 0.65, 11.0]
]

static func supports(scene_id: StringName) -> bool:
	return IDS.has(scene_id)

static func title(scene_id: StringName) -> String:
	match scene_id:
		&"forest.v10": return "FOREST DENSE FOG — a trail you can barely see along"
		&"forest.v9": return "FOREST DAWN — thin morning mist on the trail"
		&"forest.v8": return "FOREST DUSK — low sun over ground fog"
		&"forest.v7": return "FOREST FOG — a ridge trail in ground fog"
		&"forest.v6": return "FORK ENCOUNTER — a climb nearby, a bear that follows"
		&"rural_edge.v4": return "LOADING ENCOUNTER — beside the platform"
		&"town.v5": return "TERRACE ENCOUNTER — begin in the park"
		&"forest.v5": return "TREE PURSUIT — the bear can follow onto the forks"
		&"forest.v4": return "FOREST FORK — low branches beside a trail"
		&"rural_edge.v3": return "FARM ESCAPE — a loading platform beside the shed"
		&"town.v4": return "PARK LEDGE — a low terrace beside the street"
		&"forest.v1": return "FOREST — woodland trail"
		&"forest.v2": return "FOREST RIDGE — a trail above the woods"
		&"forest.v3": return "RIDGE ENCOUNTER — begin above the woods"
		&"rural_edge.v1": return "RURAL EDGE — a home beside the fields"
		&"rural_edge.v2": return "RURAL ORCHARD — paths between fruit trees"
		&"town.v1": return "TOWN — streets beside a small park"
		&"town.v2": return "TOWN BLOCK — alleys, courtyard and park"
		&"town.v3": return "ALLEY ENCOUNTER — begin behind the shops"
	return "RING — open-air tournament"

static func premise(scene_id: StringName) -> String:
	match scene_id:
		&"forest.v10": return "Dense fog closes the view to a few strides; both of you lose sight early."
		&"forest.v9": return "Thin mist and low morning sun; the far trail fades but stays readable."
		&"forest.v8": return "The low sun lights the fog; sight is limited exactly as in daylight."
		&"forest.v7": return "Fog fills the hollows; the bear loses sight of you as you lose sight of it."
		&"forest.v6": return "A fork is close, and the bear can follow you onto it."
		&"rural_edge.v4": return "Choose the nearby platform or the route around the shed."
		&"town.v5": return "Choose the low terrace or the path through the park."
		&"forest.v5": return "Hold forward + guard to climb; watch the bear pull itself up after you."
		&"forest.v4": return "Reach a low fork with forward + guard; a branch is not guaranteed refuge."
		&"rural_edge.v3": return "A loading platform offers footing when there is room to pull up."
		&"town.v4": return "A low park terrace offers another route through the street."
		&"forest.v1": return "The bear keeps moving when the trees hide it."
		&"forest.v2": return "Climb the wooded ridge to change your view."
		&"forest.v3": return "Face the bear on a wooded slope."
		&"rural_edge.v1": return "Walls, a parked truck, and the edge of everyday life."
		&"rural_edge.v2": return "Choose the orchard aisles or circle the working shed."
		&"town.v1": return "A street corner changes what you can see."
		&"town.v2": return "Circle the shops and find a different view."
		&"town.v3": return "The shops hide the street until you turn the corner."
	return "Nothing in the way."

static func valid_distance(scene_id: StringName, distance: float) -> bool:
	if not supports(scene_id) or not is_finite(distance):
		return false
	return distance >= 1.0 and distance <= 200.0 if scene_id == &"ring" else distance >= 5.0 and distance <= 40.0

# JSON text of an exact decimal tie (…5 after 15 significant digits) is rounded half-to-even
# by glibc but half-away by the Windows CRT, so the layout hash would differ per platform.
# Where the binary value is an exact tie whose kept digit is even (glibc rounds down), step
# one ulp down (positive doubles: bit pattern - 1) so both platforms print the saved digits. Every other value is unchanged.
static func _text_stable(v: float) -> float:
	if v <= 0.0:
		return v
	var digits: String = ("%.30f" % v).replace(".", "").lstrip("0")
	if digits.length() < 17:
		return v
	var rest: String = digits.substr(15)
	if not rest.begins_with("5") or not rest.substr(1).replace("0", "").is_empty():
		return v
	if int(digits.substr(14, 1)) % 2 != 0:
		return v
	var raw := PackedByteArray()
	raw.resize(8)
	raw.encode_double(0, v)
	raw.encode_s64(0, raw.decode_s64(0) - 1)
	return raw.decode_double(0)

static func layout(scene_id: StringName) -> Dictionary:
	if scene_id == &"ring":
		return {}
	if scene_id in [&"forest.v6", &"rural_edge.v4", &"town.v5"]:
		var parent: StringName = &"forest.v5" if scene_id==&"forest.v6" else &"rural_edge.v3" if scene_id==&"rural_edge.v4" else &"town.v4"
		var nearby := layout(parent).duplicate(true)
		nearby["revision"] = String(scene_id)
		var origin: Array = [4.5,-2.0] if scene_id==&"forest.v6" else [35.0,-14.0] if scene_id==&"rural_edge.v4" else [20.0,-22.0]
		nearby["spawn"] = {"human_xz":origin,"clearance_y_m":0.02,"bear_direction_xz":[-0.18,-1.0] if scene_id==&"town.v5" else [0.0,-1.0],"distance_metric":"initial_actor_origins_3d","solver":"bisection-32"}
		return nearby
	if scene_id == &"forest.v7":
		var foggy := layout(&"forest.v2").duplicate(true)
		foggy["revision"] = "forest.v7"
		foggy["atmosphere"] = {"fog":Atmosphere.ground_fog(0.09, 2.0, 1.0, 0.004)}
		return foggy
	if scene_id in [&"forest.v9", &"forest.v10"]:
		# Same ridge, trees and spawn; only the fog density (and, at dawn, the light) differ.
		var misty := layout(&"forest.v2").duplicate(true)
		misty["revision"] = String(scene_id)
		if scene_id == &"forest.v9":
			misty["atmosphere"] = {"fog":Atmosphere.ground_fog(0.05, 2.0, 1.0, 0.004), "time":"dawn"}
		else:
			misty["atmosphere"] = {"fog":Atmosphere.ground_fog(0.18, 2.0, 1.0, 0.004)}
		return misty
	if scene_id == &"forest.v8":
		var dusk := layout(&"forest.v7").duplicate(true)
		dusk["revision"] = "forest.v8"
		# Lighting only: the fog descriptor, and so every sightline, is identical to forest.v7.
		dusk["atmosphere"]["time"] = "dusk"
		return dusk
	if scene_id == &"forest.v5":
		var chase := layout(&"forest.v4").duplicate(true)
		chase["revision"] = "forest.v5"
		chase["bear_affordance_revision"] = "physical-perch-pursuit-1"
		for solid: Dictionary in chase["solids"]:
			if bool(solid.get("human_climb", false)):
				solid["bear_climb"] = true
		return chase
	if scene_id in [&"forest.v4", &"rural_edge.v3", &"town.v4"]:
		var parent_id: StringName = &"forest.v1" if scene_id == &"forest.v4" else &"rural_edge.v2" if scene_id == &"rural_edge.v3" else &"town.v2"
		var escape := layout(parent_id).duplicate(true)
		escape["revision"] = String(scene_id)
		escape["human_affordance_revision"] = "physical-perches-1"
		var solids: Array = escape["solids"]
		if scene_id == &"forest.v4":
			var trees: Array = escape["trees"]
			trees.append([8.0,-6.6,0.65,7.0])
			solids.append({"id":"low_tree_fork","kind":"climb_fork","rect":[6.5,-5.2,9.5,-3.6],"base_y":0.65,"height":0.30,"human_climb":true})
			solids.append({"id":"upper_tree_fork","kind":"climb_fork","rect":[6.5,-6.0,9.5,-5.0],"base_y":1.60,"height":0.30,"human_climb":true})
		elif scene_id == &"rural_edge.v3":
			solids.append({"id":"shed_loading_platform","kind":"climb_platform","rect":[38.0,-22.0,44.0,-17.0],"height":0.95,"human_climb":true})
		else:
			solids.append({"id":"park_terrace","kind":"climb_terrace","rect":[26.0,-27.0,32.0,-23.0],"height":0.85,"human_climb":true})
		return escape
	if scene_id == &"rural_edge.v2":
		var orchard := layout(&"rural_edge.v1").duplicate(true)
		orchard["revision"] = "rural_edge.v2"
		orchard["ground_kind"] = 7
		var trees: Array = orchard["trees"]
		# Move the old eastern windbreak clear of the authored orchard rows.
		for tree: Array in trees:
			if float(tree[0])==44.0 and float(tree[1])== -42.0:
				tree[0] = 64.0
				tree[1] = -64.0
		for x in [12.0,22.0,32.0,42.0,52.0]:
			for z in [-58.0,-48.0,-38.0]:
				trees.append([x,z,0.24,2.6,0.0,"orchard"])
		var solids: Array = orchard["solids"]
		solids.append({"id":"orchard_west_north","kind":"wall","rect":[7.0,-60.0,7.6,-47.0],"height":1.25})
		solids.append({"id":"orchard_west_south","kind":"wall","rect":[7.0,-41.0,7.6,-34.0],"height":1.25})
		solids.append({"id":"orchard_north_west","kind":"wall","rect":[8.0,-63.0,24.0,-62.4],"height":1.25})
		solids.append({"id":"orchard_north_east","kind":"wall","rect":[30.0,-63.0,58.0,-62.4],"height":1.25})
		solids.append({"id":"packing_shed","kind":"coop","rect":[44.0,-26.0,58.0,-14.0],"height":3.0,"roof_rise":1.1})
		orchard["orchard_presentation"] = {"profile":"low-fruit-crowns-1","fruit_radius_m":0.09,"fruit_tips":[3,7,11,19,23,27],"resource_behavior":false}
		return orchard
	if scene_id in [&"forest.v3",&"town.v3"]:
		var data := layout(&"forest.v2" if scene_id==&"forest.v3" else &"town.v2").duplicate(true)
		data["revision"] = String(scene_id)
		data["spawn"] = {"human_xz":[64.0,-8.0] if scene_id==&"forest.v3" else [-35.0,16.0],
			"clearance_y_m":0.02,"bear_direction_xz":[0.0,-1.0],
			"distance_metric":"initial_actor_origins_3d","solver":"bisection-32"}
		return data
	if scene_id == &"town.v2":
		var block := layout(&"town.v1").duplicate(true)
		block["revision"] = "town.v2"
		block["ground_kind"] = 5
		var solids: Array = block["solids"]
		solids.append({"id":"west_clinic","kind":"shop","rect":[-54.0,-32.0,-40.0,-10.0],"height":6.0,"sign":"CLINIC","palette":1})
		solids.append({"id":"west_north_home","kind":"house","rect":[-56.0,-57.0,-40.0,-40.0],"height":4.0,"roof_rise":1.8})
		solids.append({"id":"west_south_home","kind":"house","rect":[-54.0,-2.0,-40.0,12.0],"height":3.6,"roof_rise":1.4})
		solids.append({"id":"east_library","kind":"shop","rect":[55.0,-43.0,69.0,-22.0],"height":5.8,"sign":"LIBRARY","palette":2})
		solids.append({"id":"south_hall","kind":"shop","rect":[18.0,36.0,37.0,50.0],"height":7.4,"sign":"HALL","palette":2})
		solids.append({"id":"southwest_home","kind":"house","rect":[-62.0,33.0,-46.0,46.0],"height":3.8,"roof_rise":1.5})
		solids.append({"id":"courtyard_screen","kind":"wall","rect":[-32.5,-9.0,-31.8,8.0],"height":1.7})
		solids.append({"id":"courtyard_seat","kind":"seat","rect":[-26.0,3.0,-23.0,4.2],"height":0.65})
		# Roof and four posts are separate solids: the space beneath is really open.
		solids.append({"id":"park_shelter_roof","kind":"shelter_roof","rect":[28.0,-46.0,39.0,-36.0],"base_y":3.2,"height":0.24})
		for i in range(4):
			var x: float = 28.7 if i<2 else 38.3
			var z: float = -45.3 if i%2==0 else -36.7
			solids.append({"id":"park_shelter_post_%d"%i,"kind":"post","rect":[x-0.18,z-0.18,x+0.18,z+0.18],"height":3.2})
		var trees: Array = block["trees"]
		for tree: Array in trees:
			if float(tree[0])==38.0 and float(tree[1])== -38.0:
				tree[0] = 52.0
				tree[1] = -34.0
		for p in [Vector2(-27,-4),Vector2(-45,-65),Vector2(49,-58),Vector2(54,29),Vector2(-59,21)]:
			trees.append([p.x,p.y,0.35,6.5])
		return block
	if scene_id == &"forest.v2":
		var ridge := layout(&"forest.v1").duplicate(true)
		ridge["revision"] = "forest.v2"
		var terrain := {"origin":[32.0,-56.0],"step":4.0,"columns":17,"rows":25,"heights":[],"diagonal":"north_east--south_west"}
		for z in range(25):
			var row: Array[float] = []
			for x in range(17):
				var u: float = (float(x)-8.0)/8.0
				var v: float = (float(z)-12.0)/12.0
				# Plain squares: pow() differs in the last bit between platform libm builds.
				var su: float = 1.0-u*u
				var sv: float = 1.0-v*v
				row.append(_text_stable(2.5*(su*su)*(sv*sv)))
			terrain["heights"].append(row)
		ridge["terrain"] = terrain
		var trees: Array = ridge["trees"]
		for p in [Vector2(46,-31),Vector2(56,12),Vector2(66,-29),Vector2(74,10),Vector2(88,-25),Vector2(82,27)]:
			trees.append([p.x,p.y,0.48,8.5])
		for tree: Array in trees:
			# A traversable east-west trail crosses the ridge, with trees at its sides.
			if float(tree[0])>=32.0 and float(tree[0])<=96.0 and absf(float(tree[1])+8.0)<3.5:
				tree[1] = float(tree[1])-9.0
			tree.append(Terrain.height_at(terrain,Vector2(float(tree[0]),float(tree[1]))))
		return ridge
	var data := {"revision": String(scene_id), "floor_y": 0.0, "floor_half_extent_m": 2000.0,
		"trees": [], "solids": [], "ground_kind": 0, "collision_shape_revision":"static-shapes-1",
		"trunk_shape":{"radial_segments":12,"top_radius_ratio":0.6}}
	var trees: Array = data["trees"]
	var solids: Array = data["solids"]
	if scene_id == &"forest.v1":
		data["ground_kind"] = 0
		for p in [Vector2(9,-24), Vector2(15,-22), Vector2(20,-25), Vector2(8,-13), Vector2(15,-11), Vector2(21,-8)]:
			trees.append([p.x, p.y, 0.55, 8.0])
		for frozen: Array in FOREST_V1_SCATTER:
			trees.append(frozen.duplicate())
		# Ellipsoidal boulder uses the same triangulated surface for collision and appearance.
		solids.append({"id":"west_rock", "kind":"rock", "rect":[-16.0,-17.0,-9.0,-11.0], "height":1.5,"primitive":"ellipsoid","radial_segments":14,"rings":7})
	elif scene_id == &"rural_edge.v1":
		data["ground_kind"] = 1
		trees.append([-16.0,-22.0,0.40,5.5])
		for p in [Vector2(-38,22), Vector2(-46,12), Vector2(44,-42), Vector2(48,8), Vector2(-44,-58), Vector2(40,38)]:
			trees.append([p.x,p.y,0.45,7.0])
		solids.append({"id":"home", "kind":"house", "rect":[-18.0,4.0,4.0,16.0], "height":4.1,"roof_rise":2.1})
		solids.append({"id":"coop", "kind":"coop", "rect":[19.0,-30.0,31.0,-19.0], "height":2.8,"roof_rise":0.9})
		solids.append({"id":"truck", "kind":"truck", "rect":[7.0,-10.0,10.0,-4.0], "height":1.8})
		solids.append({"id":"fence", "kind":"fence", "rect":[18.0,3.0,19.0,12.0], "height":1.2})
		solids.append({"id":"neighbor_west","kind":"house","rect":[-58.0,-16.0,-43.0,-4.0],"height":3.2,"roof_rise":1.6})
		solids.append({"id":"neighbor_east","kind":"house","rect":[40.0,14.0,56.0,25.0],"height":3.4,"roof_rise":1.7})
		solids.append({"id":"field_shed","kind":"coop","rect":[-20.0,-70.0,-6.0,-59.0],"height":2.5,"roof_rise":0.9})
	elif scene_id == &"town.v1":
		data["ground_kind"] = 4
		for p in [Vector2(24,-35),Vector2(38,-38),Vector2(43,-24),Vector2(31,-55),Vector2(52,-48),Vector2(50,6),Vector2(-43,-42),Vector2(-46,17)]:
			trees.append([p.x,p.y,0.38,7.0])
		solids.append({"id":"west_market","kind":"shop","rect":[-30.0,-28.0,-12.0,-14.0],"height":6.8,"sign":"MARKET","palette":0})
		solids.append({"id":"east_tools","kind":"shop","rect":[15.0,3.0,34.0,18.0],"height":6.2,"sign":"TOOLS","palette":1})
		solids.append({"id":"parked_car","kind":"car","rect":[5.0,-5.0,8.0,0.0],"height":1.55})
		solids.append({"id":"north_van","kind":"truck","rect":[-9.0,-46.0,-6.0,-40.0],"height":1.8})
		solids.append({"id":"north_home","kind":"house","rect":[17.0,-68.0,32.0,-54.0],"height":4.2,"roof_rise":1.7})
		solids.append({"id":"northwest_home","kind":"house","rect":[-48.0,-68.0,-28.0,-52.0],"height":4.5,"roof_rise":1.8})
		solids.append({"id":"south_workshop","kind":"shop","rect":[-38.0,28.0,-18.0,41.0],"height":6.2,"sign":"REPAIR","palette":1})
		solids.append({"id":"east_home","kind":"house","rect":[47.0,-4.0,60.0,12.0],"height":4.5,"roof_rise":1.8})
		solids.append({"id":"park_seat","kind":"seat","rect":[34.0,-28.0,37.0,-26.8],"height":0.65})
		var lamp_positions: Array[Vector2] = [Vector2(13,-46),Vector2(13,-9),Vector2(13,28),Vector2(-10.5,-34),Vector2(-10.5,9),Vector2(-10.5,42)]
		for i in range(lamp_positions.size()):
			var p: Vector2 = lamp_positions[i]
			solids.append({"id":"streetlight_%d" % i,"kind":"pole","rect":[p.x-0.14,p.y-0.14,p.x+0.14,p.y+0.14],"height":5.2,"radial_segments":12})
	else:
		return {}
	return data

static func contract(scene_id: StringName) -> Dictionary:
	if scene_id == &"ring" or not supports(scene_id):
		return {}
	return {"scene_id":String(scene_id), "layout_revision":String(scene_id),
		"layout_hash":JSON.stringify(layout(scene_id)).sha256_text()}

static func matches_contract(scene_id: StringName, value: Variant) -> bool:
	if not (value is Dictionary):
		return false
	var expected := contract(scene_id)
	var actual: Dictionary = value
	return not expected.is_empty() and actual == expected

# Fog descriptor for a scene, or {} when the scene has none. The same value
# feeds the layout hash, the view assist, the bear sensor rig and the shader.
static func fog(scene_id: StringName) -> Dictionary:
	var atmosphere: Dictionary = layout(scene_id).get("atmosphere", {})
	return atmosphere.get("fog", {})

static func time_of_day(scene_id: StringName) -> String:
	var atmosphere: Dictionary = layout(scene_id).get("atmosphere", {})
	return String(atmosphere.get("time", "day"))

static func spawn(scene_id: StringName, distance: float) -> Dictionary:
	if not valid_distance(scene_id,distance):
		return {}
	return Spawn.positions(layout(scene_id),distance)

# Coarse habitat the bear knows at its starting site. Geometry still determines
# actual visibility and escape clearance through the sensor rig, every tick.
static func bear_habitat_id(scene_id: StringName) -> String:
	var family := String(scene_id).get_slice(".", 0)
	return family + "-habitat@1.0.0" if supports(scene_id) else ""

static func bear_context(scene_id: StringName, case_seed: int) -> BearEncounterContext:
	var context := BearContext.new()
	context.mode = BearContext.MODE_CALIBRATED
	context.case_seed = case_seed
	match String(scene_id).get_slice(".", 0):
		"forest":
			context.vegetation_cover = 0.7
			context.site_exposure = 0.1
		"rural_edge":
			context.vegetation_cover = 0.35
			context.site_exposure = 0.35
		"town":
			context.vegetation_cover = 0.05
			context.site_exposure = 0.55
		"ring":
			context.vegetation_cover = 0.0
			context.site_exposure = 1.0
	context.derive_individual_profile()
	return context

static func bear_context_text(scene_id: StringName) -> String:
	match String(scene_id).get_slice(".", 0):
		"forest":
			return "BEAR  Dense cover changes its response to a close encounter. Watch for a pause, warning or retreat; trunks can break its view."
		"rural_edge":
			return "BEAR  Mixed cover leaves room to withdraw. Watch its response as distance changes; sheds and trunks can break its view."
		"town":
			return "BEAR  Exposed ground favours earlier withdrawal. Walls can interrupt its view and constrain its way out."
	return "BEAR  Open ground leaves no cover. Watch how it assesses distance and chooses to observe, approach or withdraw."
