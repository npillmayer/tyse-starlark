inputs = (blocks.one_or_more("entries"),)

def entries(r):
    if r.args.entries != r.items:
        fail("entries must cover the ordered inputs")
    return r.args.entries

def intrinsic(r):
    bounds = [r.intrinsic(item) for item in entries(r)]
    return compose.widths(max([w.min_content for w in bounds]),
                          max([w.max_content for w in bounds]))

def compose_box(r):
    return compose.vbox(*[r.layout_at(item, r.width) for item in entries(r)])
