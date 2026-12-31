inputs = (blocks.one("body"), blocks.optional("note"))

def parts(r):
    items = (r.args.body,)
    if r.args.note != None:
        items += (r.args.note,)
    if items != r.items:
        fail("the optional note must occupy the second slot when present")
    return items

def intrinsic(r):
    bounds = [r.intrinsic(item) for item in parts(r)]
    return compose.widths(max([w.min_content for w in bounds]),
                          max([w.max_content for w in bounds]))

def compose_box(r):
    return compose.vbox(*[r.layout_at(item, r.width) for item in parts(r)])
